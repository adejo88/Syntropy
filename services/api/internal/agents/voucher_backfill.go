package agents

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// backfillBatch is one pass of the keyed-hash migration. Small so a startup
// sweep cannot hold a long transaction or pin the pool.
const backfillBatch = 200

// BackfillKeyedHashes rewrites pre-D4 voucher rows under the per-org keyed
// digest, and returns how many it converted.
//
// A keyed hash cannot be derived from a bare sha256, so the rows that can be
// migrated are exactly the ones that still hold a KMS ciphertext — every
// voucher that has never been redeemed. Redeemed rows had theirs nulled, so
// their legacy digests stay in the table until the row expires; the redeem path
// upgrades a row opportunistically whenever its code is presented again, and
// after AAA-03 a spent code is not an AAA credential, so what remains leaked is
// history, not a key.
func (s *Service) BackfillKeyedHashes(ctx context.Context) (int, error) {
	if s.codes == nil {
		return 0, errors.New("agents: voucher code hasher not configured")
	}
	if s.kms == nil {
		return 0, errors.New("agents: KMS not configured")
	}
	converted := 0
	for {
		scanned, wrote, err := s.backfillPass(ctx)
		if err != nil {
			return converted, err
		}
		converted += wrote
		if scanned < backfillBatch || wrote == 0 {
			// wrote == 0 on a full page means every row scanned is un-openable, so
			// it would be scanned again forever. Those rows wait for the redeem
			// path instead.
			return converted, nil
		}
	}
}

// backfillPass converts up to backfillBatch rows and reports how many were read
// and how many were written.
func (s *Service) backfillPass(ctx context.Context) (int, int, error) {
	type pending struct {
		id    uuid.UUID
		keyed []byte
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, code_ciphertext, code_dek_wrapped, code_kms_key_id, code_key_version
		FROM vouchers
		WHERE NOT code_hash_keyed AND code_ciphertext IS NOT NULL
		ORDER BY created_at
		LIMIT $1
	`, backfillBatch)
	if err != nil {
		return 0, 0, err
	}
	var toWrite []pending
	scanned := 0
	for rows.Next() {
		var (
			id, orgID   uuid.UUID
			cipher, dek []byte
			keyID       *string
			ver         *int
		)
		if err := rows.Scan(&id, &orgID, &cipher, &dek, &keyID, &ver); err != nil {
			rows.Close()
			return scanned, 0, err
		}
		scanned++
		plain, err := s.kms.Decrypt(kms.Envelope{
			Ciphertext: cipher, DEKWrapped: dek, KeyID: derefStr(keyID), KeyVersion: derefInt(ver),
		}, kms.AAD(orgID, kms.PurposeVoucher))
		if err != nil {
			// Sealed under a key this deployment no longer has, so the code cannot
			// be recovered and the row cannot be re-hashed here.
			continue
		}
		// Batches seal the display code and paid/special vouchers seal the grouped
		// one; normalising makes either the stored lookup form.
		norm := radiuswriter.NormalizeVoucherCode(string(plain))
		if norm == "" {
			continue
		}
		keyed, err := s.codes.CodeHash(orgID, norm)
		if err != nil {
			rows.Close()
			return scanned, 0, err
		}
		toWrite = append(toWrite, pending{id: id, keyed: keyed})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return scanned, 0, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return scanned, 0, err
	}
	defer tx.Rollback(ctx)
	wrote := 0
	for _, p := range toWrite {
		// The guard means a concurrent redeem that already migrated this row wins,
		// and this pass no-ops instead of clobbering it.
		res, err := tx.Exec(ctx, `
			UPDATE vouchers SET code_hash = $2, code_hash_keyed = true
			WHERE id = $1 AND NOT code_hash_keyed
		`, p.id, p.keyed)
		if err != nil {
			return scanned, wrote, err
		}
		wrote += int(res.RowsAffected())
	}
	if err := tx.Commit(ctx); err != nil {
		return scanned, wrote, err
	}
	return scanned, wrote, nil
}

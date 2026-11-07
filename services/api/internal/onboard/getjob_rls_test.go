package onboard

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// provision-admin reads the job right after creating the org. Under RLS the
// read must carry the new org's context; without it the row is invisible.
func TestGetJobNeedsOrgContextUnderRLS(t *testing.T) {
	dsn := os.Getenv("RLS_TEST_DATABASE_URL")
	org, job := os.Getenv("RLS_TEST_ORG_ID"), os.Getenv("RLS_TEST_JOB_ID")
	if dsn == "" || org == "" || job == "" {
		t.Skip("RLS_TEST_DATABASE_URL / RLS_TEST_ORG_ID / RLS_TEST_JOB_ID not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := &Service{pool: pool}
	orgID, jobID := uuid.MustParse(org), uuid.MustParse(job)
	if _, err := svc.GetJob(ctx, jobID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("without org context want ErrNotFound (RLS), got %v", err)
	}
	j, err := svc.GetJob(middleware.WithResolvedOrg(ctx, orgID), jobID)
	if err != nil {
		t.Fatalf("with org context: %v", err)
	}
	if j.OrgID != orgID {
		t.Fatalf("job org %s, want %s", j.OrgID, orgID)
	}
}

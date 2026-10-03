-- AAA-02: FreeRADIUS 3.2's stock post-auth insert writes the request password
-- into radpostauth.pass, so every hotspot login -- and every failed attempt --
-- stored its credential in cleartext. deploy/radius now owns a password-free
-- statement, but rows already written stay leaked at rest.
--
-- Blank the column rather than deleting rows: the username/reply/authdate trail
-- is what support uses to see brute-force attempts, and it has no secret in it.
-- A deployment that ever used CHAP had a digest there instead; it is still a
-- replayable authenticator for PAP-capable NASes, so it goes too.
UPDATE radpostauth SET pass = '' WHERE pass <> '';

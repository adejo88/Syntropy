-- Remove only the row 000065 added; rows written by enroll are left alone.
DELETE FROM nas
 WHERE router_id = 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b'
   AND description = 'live router tunnel client (000065, platform secret)';

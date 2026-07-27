ALTER TABLE user_notifications
  ADD COLUMN version BIGINT NOT NULL DEFAULT 1 AFTER status;

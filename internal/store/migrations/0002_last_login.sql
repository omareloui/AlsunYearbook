-- When the user last signed in (or signed up), and last made a request while signed in.
-- Shown in the dashboard only.
ALTER TABLE users ADD COLUMN last_login_at TEXT;
ALTER TABLE users ADD COLUMN last_seen_at TEXT;

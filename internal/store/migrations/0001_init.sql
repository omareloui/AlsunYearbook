-- Ids are 24-char hex strings: the MongoDB ObjectIds of imported rows, random ones for new rows.
-- Times are UTC RFC 3339 strings with milliseconds.

CREATE TABLE users (
    id             TEXT PRIMARY KEY,
    username       TEXT,
    password_hash  TEXT,
    first_name     TEXT NOT NULL,
    second_name    TEXT NOT NULL,
    third_name     TEXT,
    nickname       TEXT,
    gender         TEXT NOT NULL CHECK (gender IN ('MALE', 'FEMALE')),
    role           TEXT NOT NULL DEFAULT 'STUDENT'
                   CHECK (role IN ('STUDENT', 'PROFESSOR', 'SPECIAL_MENTION', 'VISITOR')),
    authority_role TEXT NOT NULL DEFAULT 'USER'
                   CHECK (authority_role IN ('ADMIN', 'ASSISTANT_ADMIN', 'ASSISTANT_TO_ADMIN', 'MODERATOR', 'USER')),
    fb             TEXT NOT NULL,
    ig             TEXT,
    twt            TEXT,
    yt             TEXT,
    current_job    TEXT,
    quote          TEXT,
    -- File names in IMAGES_DIR.
    image          TEXT,
    thumbnail      TEXT,
    is_shown       INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT NOT NULL
);

CREATE UNIQUE INDEX users_fb ON users (fb COLLATE NOCASE);
CREATE UNIQUE INDEX users_username ON users (username COLLATE NOCASE) WHERE username IS NOT NULL;
CREATE UNIQUE INDEX users_ig ON users (ig COLLATE NOCASE) WHERE ig IS NOT NULL;
CREATE UNIQUE INDEX users_twt ON users (twt COLLATE NOCASE) WHERE twt IS NOT NULL;
CREATE UNIQUE INDEX users_yt ON users (yt COLLATE NOCASE) WHERE yt IS NOT NULL;
CREATE INDEX users_role ON users (role, is_shown);

CREATE TABLE messages (
    id           TEXT PRIMARY KEY,
    author_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    receiver_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body         TEXT NOT NULL,
    is_anonymous INTEGER NOT NULL DEFAULT 0,
    is_favorite  INTEGER NOT NULL DEFAULT 0,
    is_read      INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE INDEX messages_receiver ON messages (receiver_id, created_at);
CREATE INDEX messages_author ON messages (author_id, created_at);

CREATE TABLE close_friends (
    user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    friend_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, friend_id)
);

CREATE INDEX close_friends_friend ON close_friends (friend_id);

CREATE TABLE actions (
    id               TEXT PRIMARY KEY,
    action           TEXT NOT NULL,
    signature_id     TEXT REFERENCES users (id) ON DELETE SET NULL,
    affected_user_id TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at       TEXT NOT NULL
);

CREATE INDEX actions_created ON actions (created_at);

CREATE TABLE action_fields (
    action_id TEXT NOT NULL REFERENCES actions (id) ON DELETE CASCADE,
    pos       INTEGER NOT NULL,
    field     TEXT NOT NULL,
    from_val  TEXT,
    to_val    TEXT,
    PRIMARY KEY (action_id, pos)
);

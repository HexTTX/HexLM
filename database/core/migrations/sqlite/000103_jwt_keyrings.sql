-- The console token signing secret and version live in one sealed row, so every instance signs
-- with the same one and a rotation on one reaches the others.
CREATE TABLE IF NOT EXISTS jwt_keyrings (
    id INTEGER PRIMARY KEY,
    version INTEGER NOT NULL,
    secret TEXT NOT NULL,
    updated_at DATETIME NOT NULL
);

-- The console token signing secret and version live in one sealed row, so every instance signs
-- with the same one and a rotation on one reaches the others.
CREATE TABLE IF NOT EXISTS jwt_keyrings (
    id BIGINT PRIMARY KEY,
    version BIGINT NOT NULL,
    secret TEXT NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

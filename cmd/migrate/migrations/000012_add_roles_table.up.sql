CREATE TABLE IF NOT EXISTS roles (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    level INT NOT NULL DEFAULT 0 CHECK (level >= 0),
    description TEXT
);

INSERT INTO roles (name, description, level)
VALUES
    (
        'user',
        'Can create posts and comments and manage own posts',
        1
    ),
    (
        'moderator',
        'Can update other users posts',
        2
    ),
    (
        'admin',
        'Can update and delete other users posts',
        3
    )
ON CONFLICT (name) DO NOTHING;
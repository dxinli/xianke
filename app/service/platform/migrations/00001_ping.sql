-- +goose Up
-- S0 唯一的一张表：只用来证明「迁移 → sqlc → 真 PG」链路成立。
-- ping_log 是 append-only，只带 created_at，不补 updated_at（ADR-0095）。
CREATE TABLE ping_log (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    msg        text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE ping_log;

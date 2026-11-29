-- +goose Up
CREATE TABLE subnets (
    list       text        NOT NULL CHECK (list IN ('white', 'black')),
    subnet     cidr        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (list, subnet)
);

-- +goose Down
DROP TABLE subnets;

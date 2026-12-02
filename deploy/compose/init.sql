CREATE TABLE items (
    id   bigint PRIMARY KEY,
    name text NOT NULL
);

INSERT INTO items (id, name) VALUES
    (1, 'First'),
    (2, 'Second'),
    (3, 'Third');

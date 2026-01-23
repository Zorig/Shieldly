ALTER TABLE tenants
ADD COLUMN max_files_per_day integer,
ADD COLUMN max_bytes_per_day bigint;

ALTER TABLE tenants
ADD CONSTRAINT tenants_max_files_chk CHECK (max_files_per_day IS NULL OR max_files_per_day > 0),
ADD CONSTRAINT tenants_max_bytes_chk CHECK (max_bytes_per_day IS NULL OR max_bytes_per_day > 0);

CREATE TABLE departments (
  id INT AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(60) NOT NULL,
  parent_id INT NULL,
  sibling_scope INT GENERATED ALWAYS AS (COALESCE(parent_id,0)) STORED,
  UNIQUE KEY sibling_name (sibling_scope,name),
  FOREIGN KEY(parent_id) REFERENCES departments(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE users
  ADD COLUMN department_id INT NULL,
  ADD COLUMN listed BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN avatar MEDIUMBLOB NULL,
  ADD COLUMN avatar_version INT NOT NULL DEFAULT 0,
  ADD CONSTRAINT fk_user_dept FOREIGN KEY(department_id) REFERENCES departments(id);

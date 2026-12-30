CREATE TABLE windows_release (
  id TINYINT PRIMARY KEY,
  version VARCHAR(32) NOT NULL,
  download_url VARCHAR(2048) NOT NULL,
  mandatory BOOLEAN NOT NULL,
  changed_at DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO windows_release VALUES(1,'','',false,UTC_TIMESTAMP());

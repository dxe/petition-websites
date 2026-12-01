-- Matches the messages table as it already exists in production, so this is a
-- no-op there and only creates the table in a fresh database.
CREATE TABLE IF NOT EXISTS messages (
  id INT AUTO_INCREMENT PRIMARY KEY,
  submitted_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  ip_address VARCHAR(255),
  name VARCHAR(255) NOT NULL,
  email VARCHAR(255) NOT NULL,
  phone VARCHAR(255),
  outside_us TINYINT(1) NOT NULL DEFAULT 0,
  zip VARCHAR(5),
  city VARCHAR(255),
  message TEXT,
  status VARCHAR(20) NOT NULL DEFAULT 'PENDING',
  campaign VARCHAR(32)
);

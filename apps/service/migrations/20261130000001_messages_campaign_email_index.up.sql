-- Supports the duplicate check run on every new message.
CREATE INDEX idx_campaign_email ON messages (campaign, email);

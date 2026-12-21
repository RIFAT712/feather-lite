-- Feather schema for MariaDB/MySQL (ToolsDB). Mirrors schema.sql (SQLite).
--
-- * utf8mb4_bin: comparisons are exact, as in SQLite (usernames and titles
--   keep their uniqueness rules; queries that need case-insensitive matching
--   say so explicitly with LOWER()).
-- * No FOREIGN KEY constraints: SQLite never enforced them (foreign_keys is
--   off), so adding them would newly turn on ON DELETE CASCADE deletions and
--   reject historical rows that reference deleted records.
-- * Indexed text columns are VARCHAR (MariaDB cannot index TEXT without a
--   prefix length). Wikipedia titles and usernames are at most 255 bytes.
-- * TEXT columns that default to '' in SQLite keep DEFAULT '' (allowed since
--   MariaDB 10.2; ToolsDB runs 10.6), so code that omits them still reads ''.

CREATE TABLE IF NOT EXISTS schema_migrations (
    id VARCHAR(191) NOT NULL PRIMARY KEY,
    applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS users (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    wiki_username VARCHAR(255) NOT NULL,
    role VARCHAR(32) NOT NULL DEFAULT 'participant',
    oauth_access_token TEXT,
    oauth_refresh_token TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    central_id VARCHAR(32) NULL,
    UNIQUE KEY uq_users_wiki_username (wiki_username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
-- Wikimedia CentralAuth id (OAuth "sub"), unchanged by a rename (21 Dec 2026).
ALTER TABLE users ADD COLUMN IF NOT EXISTS central_id VARCHAR(32) NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_central_id ON users(central_id);

CREATE TABLE IF NOT EXISTS contests (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    code VARCHAR(64) NOT NULL,
    name TEXT NOT NULL,
    description TEXT DEFAULT '',
    wiki_dbname VARCHAR(64) NOT NULL DEFAULT 'bnwiki',
    wiki_url VARCHAR(255) NOT NULL DEFAULT 'https://bn.wikipedia.org',
    wiki_lang VARCHAR(32) NOT NULL DEFAULT 'bn',
    wiki_tz VARCHAR(64) NOT NULL DEFAULT 'UTC',
    start_date DATETIME NOT NULL,
    end_date DATETIME NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    is_draft INT NOT NULL DEFAULT 0,
    rule_must_be_creator INT NOT NULL DEFAULT 1,
    rule_no_redirect INT NOT NULL DEFAULT 1,
    rule_no_disambig INT NOT NULL DEFAULT 1,
    rule_mainspace_only INT NOT NULL DEFAULT 1,
    rule_created_in_window INT NOT NULL DEFAULT 1,
    custom_creation_start_date DATETIME NULL,
    custom_creation_end_date DATETIME NULL,
    min_bytes INT NOT NULL DEFAULT 0,
    min_words INT NOT NULL DEFAULT 0,
    min_refs INT NOT NULL DEFAULT 0,
    max_submissions_per_user INT NOT NULL DEFAULT 0,
    rank_by_words INT NOT NULL DEFAULT 0,
    results_published_at DATETIME NULL,
    add_talk_template INT NOT NULL DEFAULT 0,
    talk_template_name TEXT DEFAULT '',
    onwiki_page_url TEXT DEFAULT '',
    pre_delete_status VARCHAR(32) NULL,
    distribute_jury_queue INT NOT NULL DEFAULT 0,
    is_umbrella INT NOT NULL DEFAULT 0,
    parent_contest_id BIGINT NULL,
    created_by_id BIGINT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uq_contests_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS contest_juries (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    contest_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    UNIQUE KEY uq_contest_juries (contest_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS contest_organizers (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    contest_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    UNIQUE KEY uq_contest_organizers (contest_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS contest_jury_restrictions (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    contest_id BIGINT NOT NULL,
    jury_user_id BIGINT NOT NULL,
    submitter_user_id BIGINT NOT NULL,
    UNIQUE KEY uq_contest_jury_restrictions (contest_id, jury_user_id, submitter_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS articles (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    contest_id BIGINT NOT NULL,
    title VARCHAR(512) NOT NULL,
    submitter_id BIGINT NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'pending',
    validation_error TEXT DEFAULT '',
    wiki_creator VARCHAR(255) DEFAULT '',
    wiki_creation_date DATETIME NULL,
    byte_count INT DEFAULT 0,
    word_count INT DEFAULT 0,
    word_count_verified INT DEFAULT 1,
    assigned_to_id BIGINT NULL,
    submitted_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    locked_until DATETIME NULL,
    locked_by_id BIGINT NULL,
    re_review_requested INT NOT NULL DEFAULT 0,
    re_review_note TEXT DEFAULT '',
    re_reviewed_at DATETIME NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS reviews (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    article_id BIGINT NOT NULL,
    reviewer_id BIGINT NOT NULL,
    status VARCHAR(32) NOT NULL,
    comment TEXT DEFAULT '',
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uq_reviews_article_reviewer (article_id, reviewer_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS talk_page_jobs (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    contest_id BIGINT NOT NULL,
    article_id BIGINT NOT NULL,
    title VARCHAR(512) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'queued',
    attempts INT NOT NULL DEFAULT 0,
    error TEXT DEFAULT '',
    retry_after DATETIME NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    processed_at DATETIME NULL,
    requested_by_id BIGINT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS notifications (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    contest_id BIGINT NOT NULL,
    article_id BIGINT NULL,
    type VARCHAR(64) NOT NULL,
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    link_url TEXT NOT NULL,
    is_read INT NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS article_messages (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    article_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    message TEXT NOT NULL,
    is_system INT NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS community_chat_messages (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    contest_id BIGINT NOT NULL,
    is_campaign_chat INT NOT NULL DEFAULT 0,
    user_id BIGINT NOT NULL,
    username VARCHAR(255) NOT NULL,
    user_role VARCHAR(32) NOT NULL DEFAULT 'participant',
    message TEXT NOT NULL,
    is_deleted INT NOT NULL DEFAULT 0,
    deleted_by VARCHAR(255) NULL,
    deleted_reason TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    reply_to_id BIGINT NULL,
    edited_at DATETIME NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
-- Chat replies and edits (21 Dec 2026): for databases created before them.
ALTER TABLE community_chat_messages ADD COLUMN IF NOT EXISTS reply_to_id BIGINT NULL;
ALTER TABLE community_chat_messages ADD COLUMN IF NOT EXISTS edited_at DATETIME NULL;

CREATE TABLE IF NOT EXISTS user_chat_moderation (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    username VARCHAR(255) NOT NULL,
    contest_id BIGINT NULL,
    action VARCHAR(32) NOT NULL,
    timeout_until DATETIME NULL,
    reason TEXT NOT NULL,
    moderated_by VARCHAR(255) NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE INDEX IF NOT EXISTS idx_articles_contest_keyset ON articles(contest_id, id);
CREATE INDEX IF NOT EXISTS idx_articles_contest_status ON articles(contest_id, status, id);
CREATE INDEX IF NOT EXISTS idx_articles_jury_queue ON articles(contest_id, assigned_to_id, status, id);
CREATE INDEX IF NOT EXISTS idx_articles_submitter ON articles(contest_id, submitter_id);
CREATE INDEX IF NOT EXISTS idx_articles_submitter_keyset ON articles(contest_id, submitter_id, id);
CREATE INDEX IF NOT EXISTS idx_articles_contest_dates ON articles(contest_id, submitted_at);
CREATE INDEX IF NOT EXISTS idx_articles_assigned_status ON articles(contest_id, assigned_to_id, status);
CREATE INDEX IF NOT EXISTS idx_articles_contest_title ON articles(contest_id, title);
-- An article can be entered in a contest only once (closes the submit race).
CREATE UNIQUE INDEX IF NOT EXISTS uq_articles_contest_title ON articles(contest_id, title);
CREATE INDEX IF NOT EXISTS idx_reviews_reviewer_contest ON reviews(reviewer_id, article_id);
CREATE INDEX IF NOT EXISTS idx_articles_rereview ON articles(contest_id, re_review_requested, id);
CREATE INDEX IF NOT EXISTS idx_notifications_user_unread ON notifications(user_id, is_read, id);
CREATE INDEX IF NOT EXISTS idx_notifications_user_all ON notifications(user_id, id);
CREATE INDEX IF NOT EXISTS idx_article_messages_article ON article_messages(article_id, id);
CREATE INDEX IF NOT EXISTS idx_article_messages_user ON article_messages(user_id);
CREATE INDEX IF NOT EXISTS idx_chat_contest_keyset ON community_chat_messages(contest_id, is_campaign_chat, id);
CREATE INDEX IF NOT EXISTS idx_chat_user ON community_chat_messages(user_id);
CREATE INDEX IF NOT EXISTS idx_chat_mod_user_contest ON user_chat_moderation(user_id, contest_id, id);
CREATE INDEX IF NOT EXISTS idx_chat_mod_username ON user_chat_moderation(username, contest_id);
CREATE INDEX IF NOT EXISTS idx_contest_organizers_contest ON contest_organizers(contest_id);
CREATE INDEX IF NOT EXISTS idx_contest_organizers_user ON contest_organizers(user_id);
CREATE INDEX IF NOT EXISTS idx_reviews_article ON reviews(article_id);
CREATE INDEX IF NOT EXISTS idx_reviews_reviewer ON reviews(reviewer_id);
CREATE INDEX IF NOT EXISTS idx_talk_jobs_status ON talk_page_jobs(status, id);
CREATE INDEX IF NOT EXISTS idx_talk_jobs_queue ON talk_page_jobs(status, attempts, id);
CREATE INDEX IF NOT EXISTS idx_talk_jobs_contest ON talk_page_jobs(contest_id, status, id);
CREATE INDEX IF NOT EXISTS idx_talk_jobs_article ON talk_page_jobs(contest_id, article_id);
CREATE INDEX IF NOT EXISTS idx_contests_parent ON contests(parent_contest_id);
CREATE INDEX IF NOT EXISTS idx_contests_is_umbrella ON contests(is_umbrella);
-- Covering indexes for the statistics/standings aggregates (answered from
-- the index alone instead of reading every wide article row).
CREATE INDEX IF NOT EXISTS idx_articles_stats_status ON articles(contest_id, status, word_count);
CREATE INDEX IF NOT EXISTS idx_articles_stats_day ON articles(contest_id, submitted_at, word_count, status);
CREATE INDEX IF NOT EXISTS idx_articles_stats_submitter2 ON articles(contest_id, submitter_id, status, word_count, byte_count);
CREATE INDEX IF NOT EXISTS idx_reviews_article_time ON reviews(article_id, timestamp, reviewer_id, status);

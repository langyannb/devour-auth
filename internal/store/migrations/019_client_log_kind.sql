-- 日志类型：log=运行日志，crash=崩溃/异常报告（crash-*.log、note-*.log）
ALTER TABLE client_log_chunks ADD COLUMN kind TEXT NOT NULL DEFAULT 'log';

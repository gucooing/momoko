-- 游戏服务器托管不提供备份与回档，清理它留下的数据：
--   1. 数据表 game_server_backups（ent 自动迁移不会删除已不在 schema 中的表）；
--   2. 变更记录里备份一类（kind = backup：备份、删除备份、回档、定时备份设置）的记录。
-- 服务端目录里 .momoko/backups 下的备份文件不在这里处理。
-- 标识符使用双引号，MySQL 下由执行器改写为反引号。

DROP TABLE IF EXISTS "game_server_backups";

DELETE FROM "game_server_histories" WHERE "kind" = 'backup';

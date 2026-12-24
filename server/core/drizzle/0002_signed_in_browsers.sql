ALTER TABLE `devices` ADD `session_id` text;--> statement-breakpoint
CREATE INDEX `devices_session_id` ON `devices` (`session_id`);
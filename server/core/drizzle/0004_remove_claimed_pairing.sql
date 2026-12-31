CREATE TRIGGER `remove_claimed_pairing`
AFTER DELETE ON `machines`
BEGIN
  DELETE FROM `pairings` WHERE `id` = OLD.`pairing_id`;
END;

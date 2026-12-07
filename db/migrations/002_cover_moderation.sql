-- HU28. Migración acumulativa: incluye delete_comment y remove_cover, sin depender de la antigua 001.
-- Ejecutar antes de desplegar esta versión sobre una base existente.
BEGIN;
ALTER TABLE moderation_actions DROP CONSTRAINT IF EXISTS moderation_actions_action_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_action_check
    CHECK (action IN ('hide_story', 'unhide_story', 'dismiss_reports',
                      'suspend_user', 'unsuspend_user', 'change_role', 'delete_comment', 'remove_cover'));
COMMIT;

-- Ejecutar una vez en las bases existentes antes de desplegar la moderación de comentarios.
-- Las instalaciones nuevas ya incluyen esta acción en db/schema.sql.
BEGIN;
ALTER TABLE moderation_actions DROP CONSTRAINT IF EXISTS moderation_actions_action_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_action_check
    CHECK (action IN ('hide_story', 'unhide_story', 'dismiss_reports',
                      'suspend_user', 'unsuspend_user', 'change_role', 'delete_comment'));
COMMIT;

-- +goose Up

CREATE SEQUENCE class_feed_alert_cursor_seq;

CREATE TABLE class_feed_alerts (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    cursor bigint NOT NULL DEFAULT nextval('class_feed_alert_cursor_seq'),
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    entity_id uuid NOT NULL,
    type text NOT NULL CHECK (type IN (
        'note', 'chapter', 'document', 'homework', 'assessment',
        'announcement', 'room_change', 'schedule_change'
    )),
    message text NOT NULL CHECK (BTRIM(message) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    available_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, id)
);

ALTER SEQUENCE class_feed_alert_cursor_seq
    OWNED BY class_feed_alerts.cursor;

CREATE UNIQUE INDEX class_feed_alerts_cursor_idx
    ON class_feed_alerts (cursor);

CREATE INDEX class_feed_alerts_class_available_idx
    ON class_feed_alerts (class_id, available_at, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION record_class_feed_announcement_alert()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    announcement record;
BEGIN
    IF NEW.class_id IS NULL OR (NEW.role IS NOT NULL AND NEW.role <> 'student') THEN
        RETURN NEW;
    END IF;

    PERFORM pg_advisory_xact_lock(645213, 1);

    SELECT id, kind, title, body, starts_at
    INTO announcement
    FROM news
    WHERE id = NEW.news_id;

    IF NOT FOUND THEN
        RETURN NEW;
    END IF;

    INSERT INTO class_feed_alerts (
        id, class_id, entity_id, type, message, available_at
    )
    VALUES (
        announcement.id,
        NEW.class_id,
        announcement.id,
        CASE WHEN announcement.kind = 'room_change'
             THEN 'room_change' ELSE 'announcement' END,
        CONCAT_WS(
            ' — ',
            NULLIF(BTRIM(announcement.title), ''),
            NULLIF(BTRIM(announcement.body), '')
        ),
        COALESCE(announcement.starts_at, now())
    )
    ON CONFLICT (class_id, id) DO NOTHING;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER news_target_class_feed_alert_trigger
AFTER INSERT ON news_targets
FOR EACH ROW
EXECUTE FUNCTION record_class_feed_announcement_alert();

-- +goose StatementBegin
CREATE FUNCTION activate_class_feed_announcement_alert()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.transition_type <> 'start' THEN
        RETURN OLD;
    END IF;

    IF EXISTS (
        SELECT 1
        FROM news
        JOIN news_targets
          ON news_targets.news_id = news.id
         AND news_targets.class_id = OLD.class_id
         AND (news_targets.role IS NULL OR news_targets.role = 'student')
        WHERE news.id = OLD.entity_id
          AND (news.expires_at IS NULL OR news.expires_at > now())
    ) THEN
        PERFORM pg_advisory_xact_lock(645213, 1);
        UPDATE class_feed_alerts
        SET cursor = nextval('class_feed_alert_cursor_seq'),
            created_at = now(),
            available_at = now()
        WHERE class_id = OLD.class_id
          AND id = OLD.entity_id;
    END IF;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER class_feed_alert_start_transition_trigger
AFTER DELETE ON class_feed_transitions
FOR EACH ROW
EXECUTE FUNCTION activate_class_feed_announcement_alert();

-- +goose Down

DROP TRIGGER IF EXISTS class_feed_alert_start_transition_trigger ON class_feed_transitions;
DROP FUNCTION IF EXISTS activate_class_feed_announcement_alert();
DROP TRIGGER IF EXISTS news_target_class_feed_alert_trigger ON news_targets;
DROP FUNCTION IF EXISTS record_class_feed_announcement_alert();
DROP TABLE IF EXISTS class_feed_alerts;
DROP SEQUENCE IF EXISTS class_feed_alert_cursor_seq;

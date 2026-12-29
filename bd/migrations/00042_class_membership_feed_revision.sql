-- +goose Up

CREATE SEQUENCE class_membership_feed_revision_seq;

ALTER TABLE class_memberships
    ADD COLUMN feed_revision bigint NOT NULL
        DEFAULT nextval('class_membership_feed_revision_seq');

ALTER SEQUENCE class_membership_feed_revision_seq
    OWNED BY class_memberships.feed_revision;

-- +goose StatementBegin
CREATE FUNCTION touch_class_membership_feed_revision()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.status IS DISTINCT FROM OLD.status
       OR NEW.requested_at IS DISTINCT FROM OLD.requested_at THEN
        NEW.feed_revision := nextval('class_membership_feed_revision_seq');
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER class_membership_feed_revision_trigger
BEFORE UPDATE OF status, requested_at ON class_memberships
FOR EACH ROW
EXECUTE FUNCTION touch_class_membership_feed_revision();

-- +goose StatementBegin
CREATE FUNCTION record_agenda_tombstone(
    target_class_id uuid,
    target_entity_id uuid
)
RETURNS void
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO class_feed_tombstones (class_id, scope, entity_id, deleted_at)
    VALUES (target_class_id, 'agenda', target_entity_id, now())
    ON CONFLICT (class_id, scope, entity_id) DO UPDATE
    SET deleted_at = EXCLUDED.deleted_at;

    INSERT INTO class_feed_versions (class_id, scope, revision, updated_at)
    VALUES (target_class_id, 'agenda', 1, now())
    ON CONFLICT (class_id, scope) DO UPDATE
    SET revision = class_feed_versions.revision + 1,
        updated_at = EXCLUDED.updated_at;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION tombstone_deleted_class_agenda_item()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    target_class_id uuid;
BEGIN
    SELECT class_subjects.class_id INTO target_class_id
    FROM class_subjects
    JOIN classes ON classes.id = class_subjects.class_id
    WHERE class_subjects.id = OLD.class_subject_id;

    IF target_class_id IS NOT NULL THEN
        PERFORM record_agenda_tombstone(target_class_id, OLD.id);
    END IF;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER homework_feed_tombstone_trigger
BEFORE DELETE ON homework
FOR EACH ROW
EXECUTE FUNCTION tombstone_deleted_class_agenda_item();

CREATE TRIGGER assessments_feed_tombstone_trigger
BEFORE DELETE ON assessments
FOR EACH ROW
EXECUTE FUNCTION tombstone_deleted_class_agenda_item();

CREATE INDEX news_expires_at_idx
    ON news (expires_at)
    WHERE expires_at IS NOT NULL;

CREATE TABLE class_feed_transitions (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    entity_id uuid NOT NULL,
    transition_at timestamptz NOT NULL,
    transition_type text NOT NULL CHECK (transition_type IN ('start', 'expire')),
    PRIMARY KEY (class_id, entity_id, transition_at, transition_type)
);

CREATE INDEX class_feed_transitions_due_idx
    ON class_feed_transitions (transition_at);

-- +goose StatementBegin
DO $$
DECLARE
    expired_announcement record;
BEGIN
    FOR expired_announcement IN
        SELECT DISTINCT news_targets.class_id, news.id
        FROM news
        JOIN news_targets ON news_targets.news_id = news.id
        WHERE news.expires_at <= now()
          AND news_targets.class_id IS NOT NULL
          AND (news_targets.role IS NULL OR news_targets.role = 'student')
    LOOP
        PERFORM record_agenda_tombstone(
            expired_announcement.class_id,
            expired_announcement.id
        );
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION schedule_class_announcement_transitions()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    announcement record;
BEGIN
    SELECT starts_at, expires_at INTO announcement
    FROM news
    WHERE id = NEW.news_id;

    IF NEW.class_id IS NOT NULL AND (NEW.role IS NULL OR NEW.role = 'student') THEN
        IF announcement.starts_at IS NOT NULL AND announcement.starts_at > now() THEN
            INSERT INTO class_feed_transitions (
                class_id, entity_id, transition_at, transition_type
            )
            VALUES (NEW.class_id, NEW.news_id, announcement.starts_at, 'start')
            ON CONFLICT DO NOTHING;
        END IF;
        IF announcement.expires_at IS NOT NULL AND announcement.expires_at > now() THEN
            INSERT INTO class_feed_transitions (
                class_id, entity_id, transition_at, transition_type
            )
            VALUES (NEW.class_id, NEW.news_id, announcement.expires_at, 'expire')
            ON CONFLICT DO NOTHING;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER news_target_feed_transition_trigger
AFTER INSERT ON news_targets
FOR EACH ROW
EXECUTE FUNCTION schedule_class_announcement_transitions();

INSERT INTO class_feed_transitions (
    class_id, entity_id, transition_at, transition_type
)
SELECT news_targets.class_id, news.id, news.starts_at, 'start'
FROM news
JOIN news_targets ON news_targets.news_id = news.id
WHERE news.starts_at > now()
  AND news_targets.class_id IS NOT NULL
  AND (news_targets.role IS NULL OR news_targets.role = 'student')
UNION ALL
SELECT news_targets.class_id, news.id, news.expires_at, 'expire'
FROM news
JOIN news_targets ON news_targets.news_id = news.id
WHERE news.expires_at > now()
  AND news_targets.class_id IS NOT NULL
  AND (news_targets.role IS NULL OR news_targets.role = 'student')
ON CONFLICT DO NOTHING;

-- +goose StatementBegin
CREATE FUNCTION tombstone_archived_class_announcement()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    target record;
BEGIN
    DELETE FROM class_feed_transitions WHERE entity_id = NEW.id;
    FOR target IN
        SELECT DISTINCT class_id
        FROM news_targets
        WHERE news_id = NEW.id
          AND class_id IS NOT NULL
          AND (role IS NULL OR role = 'student')
    LOOP
        PERFORM record_agenda_tombstone(target.class_id, NEW.id);
    END LOOP;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER news_feed_archive_tombstone_trigger
AFTER UPDATE OF expires_at ON news
FOR EACH ROW
WHEN (
    NEW.expires_at IS NOT NULL
    AND NEW.expires_at <= now()
    AND (OLD.expires_at IS NULL OR OLD.expires_at > now())
)
EXECUTE FUNCTION tombstone_archived_class_announcement();

-- +goose StatementBegin
CREATE FUNCTION tombstone_deleted_class_announcement()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    target record;
BEGIN
    DELETE FROM class_feed_transitions WHERE entity_id = OLD.id;
    FOR target IN
        SELECT DISTINCT class_id
        FROM news_targets
        WHERE news_id = OLD.id
          AND class_id IS NOT NULL
          AND (role IS NULL OR role = 'student')
    LOOP
        PERFORM record_agenda_tombstone(target.class_id, OLD.id);
    END LOOP;
    RETURN OLD;
END;
$$;

CREATE TRIGGER news_feed_delete_tombstone_trigger
BEFORE DELETE ON news
FOR EACH ROW
EXECUTE FUNCTION tombstone_deleted_class_announcement();

-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION tombstone_removed_class_announcement_target()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.class_id IS NOT NULL
       AND EXISTS (SELECT 1 FROM news WHERE id = OLD.news_id)
       AND EXISTS (SELECT 1 FROM classes WHERE id = OLD.class_id)
       AND (OLD.role IS NULL OR OLD.role = 'student') THEN
        DELETE FROM class_feed_transitions
        WHERE class_id = OLD.class_id AND entity_id = OLD.news_id;
        PERFORM record_agenda_tombstone(OLD.class_id, OLD.news_id);
    END IF;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER news_target_feed_tombstone_trigger
AFTER DELETE ON news_targets
FOR EACH ROW
EXECUTE FUNCTION tombstone_removed_class_announcement_target();

-- +goose StatementBegin
CREATE FUNCTION process_due_class_feed_transitions()
RETURNS void
LANGUAGE plpgsql
AS $$
DECLARE
    transition record;
BEGIN
    FOR transition IN
        DELETE FROM class_feed_transitions
        WHERE transition_at <= now()
        RETURNING class_id, entity_id, transition_type
    LOOP
        IF transition.transition_type = 'expire' THEN
            PERFORM record_agenda_tombstone(transition.class_id, transition.entity_id);
        ELSE
            INSERT INTO class_feed_versions (class_id, scope, revision, updated_at)
            VALUES (transition.class_id, 'agenda', 1, now())
            ON CONFLICT (class_id, scope) DO UPDATE
            SET revision = class_feed_versions.revision + 1,
                updated_at = now();
        END IF;
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down

DROP FUNCTION IF EXISTS process_due_class_feed_transitions();
DROP TRIGGER IF EXISTS news_target_feed_tombstone_trigger ON news_targets;
DROP FUNCTION IF EXISTS tombstone_removed_class_announcement_target();
DROP TRIGGER IF EXISTS news_feed_delete_tombstone_trigger ON news;
DROP FUNCTION IF EXISTS tombstone_deleted_class_announcement();
DROP TRIGGER IF EXISTS news_feed_archive_tombstone_trigger ON news;
DROP FUNCTION IF EXISTS tombstone_archived_class_announcement();
DROP TRIGGER IF EXISTS news_target_feed_transition_trigger ON news_targets;
DROP FUNCTION IF EXISTS schedule_class_announcement_transitions();
DROP TABLE IF EXISTS class_feed_transitions;
DROP INDEX IF EXISTS news_expires_at_idx;
DROP TRIGGER IF EXISTS assessments_feed_tombstone_trigger ON assessments;
DROP TRIGGER IF EXISTS homework_feed_tombstone_trigger ON homework;
DROP FUNCTION IF EXISTS tombstone_deleted_class_agenda_item();
DROP FUNCTION IF EXISTS record_agenda_tombstone(uuid, uuid);
DROP TRIGGER IF EXISTS class_membership_feed_revision_trigger ON class_memberships;
DROP FUNCTION IF EXISTS touch_class_membership_feed_revision();
ALTER TABLE class_memberships DROP COLUMN IF EXISTS feed_revision;
DROP SEQUENCE IF EXISTS class_membership_feed_revision_seq;

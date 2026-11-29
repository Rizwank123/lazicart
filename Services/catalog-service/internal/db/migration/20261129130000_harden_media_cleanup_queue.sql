-- +goose Up
-- +goose StatementBegin
ALTER TABLE "public"."media_object_deletions"
    ADD COLUMN IF NOT EXISTS "available_at" timestamptz NOT NULL DEFAULT NOW(),
    ADD COLUMN IF NOT EXISTS "claimed_until" timestamptz;

ALTER TABLE "public"."media_object_deletions"
    ALTER COLUMN "created_at" TYPE timestamptz USING "created_at" AT TIME ZONE 'UTC';

DROP INDEX IF EXISTS "public"."idx_media_object_deletions_pending";
CREATE INDEX "idx_media_object_deletions_pending"
    ON "public"."media_object_deletions" ("available_at", "created_at")
    WHERE "claimed_until" IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS "public"."idx_media_object_deletions_pending";

ALTER TABLE "public"."media_object_deletions"
    DROP COLUMN IF EXISTS "claimed_until",
    DROP COLUMN IF EXISTS "available_at";

ALTER TABLE "public"."media_object_deletions"
    ALTER COLUMN "created_at" TYPE timestamp USING "created_at" AT TIME ZONE 'UTC';
-- +goose StatementEnd

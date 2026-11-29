-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS "public"."media_object_deletions" (
    "id" uuid NOT NULL DEFAULT gen_random_uuid(),
    "object_key" text NOT NULL,
    "attempts" int NOT NULL DEFAULT 0,
    "last_error" text,
    "created_at" timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY ("id"),
    CONSTRAINT "uq_media_object_deletions_object_key" UNIQUE ("object_key")
);

CREATE INDEX IF NOT EXISTS "idx_media_object_deletions_pending"
    ON "public"."media_object_deletions" ("created_at");

-- Preserve the primary flags demoted by this migration so Down can restore
-- the exact pre-migration state.
CREATE TABLE IF NOT EXISTS "public"."product_images_primary_demotions" (
    "image_id" uuid NOT NULL,
    "product_id" uuid NOT NULL,
    PRIMARY KEY ("image_id")
);

WITH ranked AS (
    SELECT
        "id",
        "product_id",
        ROW_NUMBER() OVER (
            PARTITION BY "product_id"
            ORDER BY "is_primary" DESC, "display_order" ASC, "created_at" ASC, "id" ASC
        ) AS position
    FROM "public"."product_images"
    WHERE "deleted_at" IS NULL AND "is_primary" = true
)
INSERT INTO "public"."product_images_primary_demotions" ("image_id", "product_id")
SELECT "id", "product_id"
FROM ranked
WHERE position > 1
ON CONFLICT ("image_id") DO NOTHING;

WITH ranked AS (
    SELECT
        "id",
        ROW_NUMBER() OVER (
            PARTITION BY "product_id"
            ORDER BY "is_primary" DESC, "display_order" ASC, "created_at" ASC, "id" ASC
        ) AS position
    FROM "public"."product_images"
    WHERE "deleted_at" IS NULL AND "is_primary" = true
)
UPDATE "public"."product_images"
SET "is_primary" = false
WHERE "id" IN (SELECT "id" FROM ranked WHERE position > 1);

CREATE UNIQUE INDEX IF NOT EXISTS "uq_product_images_single_primary"
    ON "public"."product_images" ("product_id")
    WHERE "is_primary" = true AND "deleted_at" IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Pending cleanup jobs point to objects that still exist in object storage.
-- Refuse the rollback instead of silently losing the only retry record.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM "public"."media_object_deletions") THEN
        RAISE EXCEPTION 'cannot roll back media cleanup while object deletions are pending';
    END IF;
END $$;

DROP INDEX IF EXISTS "public"."uq_product_images_single_primary";

UPDATE "public"."product_images" AS image
SET "is_primary" = true
FROM "public"."product_images_primary_demotions" AS demotion
WHERE image."id" = demotion."image_id";

DROP TABLE IF EXISTS "public"."product_images_primary_demotions";
DROP TABLE IF EXISTS "public"."media_object_deletions";
-- +goose StatementEnd

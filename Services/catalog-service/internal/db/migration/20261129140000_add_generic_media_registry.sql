-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS "public"."media_objects" (
    "id" uuid NOT NULL DEFAULT gen_random_uuid(),
    "owner_id" uuid NOT NULL,
    "object_key" text NOT NULL,
    "public_url" text NOT NULL,
    "content_type" text NOT NULL,
    "size" bigint NOT NULL,
    "created_at" timestamptz NOT NULL DEFAULT NOW(),
    "updated_at" timestamptz NOT NULL DEFAULT NOW(),
    "deleted_at" timestamptz,
    PRIMARY KEY ("id"),
    CONSTRAINT "uq_media_objects_object_key" UNIQUE ("object_key"),
    CONSTRAINT "uq_media_objects_public_url" UNIQUE ("public_url"),
    CONSTRAINT "ck_media_objects_size" CHECK ("size" >= 0)
);

CREATE INDEX IF NOT EXISTS "idx_media_objects_owner_id"
    ON "public"."media_objects" ("owner_id")
    WHERE "deleted_at" IS NULL;

ALTER TABLE "public"."product_images"
    ADD COLUMN IF NOT EXISTS "media_object_id" uuid,
    ADD COLUMN IF NOT EXISTS "thumbnail_media_object_id" uuid;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'fk_product_images_media_object'
          AND conrelid = 'public.product_images'::regclass
    ) THEN
        ALTER TABLE "public"."product_images"
            ADD CONSTRAINT "fk_product_images_media_object"
            FOREIGN KEY ("media_object_id")
            REFERENCES "public"."media_objects" ("id")
            ON DELETE RESTRICT;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'fk_product_images_thumbnail_media_object'
          AND conrelid = 'public.product_images'::regclass
    ) THEN
        ALTER TABLE "public"."product_images"
            ADD CONSTRAINT "fk_product_images_thumbnail_media_object"
            FOREIGN KEY ("thumbnail_media_object_id")
            REFERENCES "public"."media_objects" ("id")
            ON DELETE RESTRICT;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS "idx_product_images_media_object_id"
    ON "public"."product_images" ("media_object_id")
    WHERE "media_object_id" IS NOT NULL AND "deleted_at" IS NULL;

CREATE INDEX IF NOT EXISTS "idx_product_images_thumbnail_media_object_id"
    ON "public"."product_images" ("thumbnail_media_object_id")
    WHERE "thumbnail_media_object_id" IS NOT NULL AND "deleted_at" IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS "public"."idx_product_images_thumbnail_media_object_id";
DROP INDEX IF EXISTS "public"."idx_product_images_media_object_id";

ALTER TABLE "public"."product_images"
    DROP CONSTRAINT IF EXISTS "fk_product_images_thumbnail_media_object",
    DROP CONSTRAINT IF EXISTS "fk_product_images_media_object";

ALTER TABLE "public"."product_images"
    DROP COLUMN IF EXISTS "thumbnail_media_object_id",
    DROP COLUMN IF EXISTS "media_object_id";

DROP TABLE IF EXISTS "public"."media_objects";
-- +goose StatementEnd

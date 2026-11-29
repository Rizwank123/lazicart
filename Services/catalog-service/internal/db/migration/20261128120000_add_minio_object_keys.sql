-- +goose Up
-- +goose StatementBegin
ALTER TABLE "public"."product_images"
    ADD COLUMN IF NOT EXISTS "storage_key" text,
    ADD COLUMN IF NOT EXISTS "thumbnail_storage_key" text;

CREATE UNIQUE INDEX IF NOT EXISTS "idx_product_images_storage_key"
    ON "public"."product_images" ("storage_key")
    WHERE "storage_key" IS NOT NULL AND "deleted_at" IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS "idx_product_images_thumbnail_storage_key"
    ON "public"."product_images" ("thumbnail_storage_key")
    WHERE "thumbnail_storage_key" IS NOT NULL AND "deleted_at" IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS "idx_product_images_thumbnail_storage_key";
DROP INDEX IF EXISTS "idx_product_images_storage_key";
ALTER TABLE "public"."product_images"
    DROP COLUMN IF EXISTS "thumbnail_storage_key",
    DROP COLUMN IF EXISTS "storage_key";
-- +goose StatementEnd

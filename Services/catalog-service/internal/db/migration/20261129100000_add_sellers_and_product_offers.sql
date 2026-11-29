-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS "public"."sellers" (
    "id" uuid NOT NULL DEFAULT gen_random_uuid(),
    "user_id" uuid NOT NULL,
    "business_name" varchar(255) NOT NULL,
    "description" text,
    "is_active" boolean NOT NULL DEFAULT true,
    "created_at" timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "deleted_at" timestamp,
    PRIMARY KEY ("id"),
    CONSTRAINT "uq_sellers_user_id" UNIQUE ("user_id")
);

ALTER TABLE "public"."products"
    ADD COLUMN IF NOT EXISTS "seller_id" uuid;

CREATE INDEX IF NOT EXISTS "idx_products_seller_id"
    ON "public"."products" ("seller_id")
    WHERE "deleted_at" IS NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'fk_products_seller'
          AND conrelid = 'public.products'::regclass
    ) THEN
        ALTER TABLE "public"."products"
            ADD CONSTRAINT "fk_products_seller"
            FOREIGN KEY ("seller_id")
            REFERENCES "public"."sellers" ("id")
            ON DELETE SET NULL;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS "public"."product_offers" (
    "id" uuid NOT NULL DEFAULT gen_random_uuid(),
    "product_id" uuid NOT NULL,
    "seller_id" uuid NOT NULL,
    "title" varchar(255) NOT NULL,
    "discount_type" varchar(20) NOT NULL,
    "discount_value" numeric(12,2) NOT NULL,
    "starts_at" timestamp NOT NULL,
    "ends_at" timestamp NOT NULL,
    "is_active" boolean NOT NULL DEFAULT true,
    "created_at" timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "deleted_at" timestamp,
    PRIMARY KEY ("id"),
    CONSTRAINT "fk_product_offers_product"
        FOREIGN KEY ("product_id")
        REFERENCES "public"."products" ("id")
        ON DELETE CASCADE,
    CONSTRAINT "fk_product_offers_seller"
        FOREIGN KEY ("seller_id")
        REFERENCES "public"."sellers" ("id")
        ON DELETE CASCADE,
    CONSTRAINT "ck_product_offers_discount_type"
        CHECK ("discount_type" IN ('percentage', 'fixed')),
    CONSTRAINT "ck_product_offers_discount_value"
        CHECK (
            ("discount_type" = 'percentage' AND "discount_value" > 0 AND "discount_value" <= 100)
            OR
            ("discount_type" = 'fixed' AND "discount_value" > 0)
        ),
    CONSTRAINT "ck_product_offers_dates"
        CHECK ("ends_at" > "starts_at")
);

CREATE INDEX IF NOT EXISTS "idx_product_offers_product_id"
    ON "public"."product_offers" ("product_id")
    WHERE "deleted_at" IS NULL;

CREATE INDEX IF NOT EXISTS "idx_product_offers_seller_id"
    ON "public"."product_offers" ("seller_id")
    WHERE "deleted_at" IS NULL;

CREATE INDEX IF NOT EXISTS "idx_product_offers_active_window"
    ON "public"."product_offers" ("product_id", "starts_at", "ends_at")
    WHERE "is_active" = true AND "deleted_at" IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "public"."product_offers";
ALTER TABLE "public"."products"
    DROP CONSTRAINT IF EXISTS "fk_products_seller";
DROP INDEX IF EXISTS "idx_products_seller_id";
ALTER TABLE "public"."products"
    DROP COLUMN IF EXISTS "seller_id";
DROP TABLE IF EXISTS "public"."sellers";
-- +goose StatementEnd

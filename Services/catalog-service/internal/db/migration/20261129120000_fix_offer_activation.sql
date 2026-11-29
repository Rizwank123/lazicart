-- +goose Up
-- +goose StatementBegin
-- Older installations stored offer windows as timezone-naive UTC values.
-- Only convert those columns; converting an existing timestamptz through
-- AT TIME ZONE would reinterpret it in the database session timezone.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'product_offers'
          AND column_name = 'starts_at'
          AND data_type = 'timestamp without time zone'
    ) THEN
        ALTER TABLE "public"."product_offers"
            ALTER COLUMN "starts_at" TYPE timestamptz USING "starts_at" AT TIME ZONE 'UTC',
            ALTER COLUMN "ends_at" TYPE timestamptz USING "ends_at" AT TIME ZONE 'UTC';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- The predecessor migration used timezone-naive UTC columns and a non-unique
-- active-window index. Preserve overlapping offers when rolling back.
ALTER TABLE "public"."product_offers"
    ALTER COLUMN "starts_at" TYPE timestamp USING "starts_at" AT TIME ZONE 'UTC',
    ALTER COLUMN "ends_at" TYPE timestamp USING "ends_at" AT TIME ZONE 'UTC';
-- +goose StatementEnd

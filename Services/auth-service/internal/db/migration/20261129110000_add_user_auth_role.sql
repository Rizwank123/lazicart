-- +goose Up
-- +goose StatementBegin
ALTER TABLE "public"."user_auth"
    ADD COLUMN IF NOT EXISTS "role" varchar(32);

UPDATE "public"."user_auth"
SET "role" = 'user'
WHERE "role" IS NULL OR "role" = '';

ALTER TABLE "public"."user_auth"
    ALTER COLUMN "role" SET DEFAULT 'user',
    ALTER COLUMN "role" SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'ck_user_auth_role'
          AND conrelid = 'public.user_auth'::regclass
    ) THEN
        ALTER TABLE "public"."user_auth"
            ADD CONSTRAINT "ck_user_auth_role"
            CHECK ("role" IN ('user', 'seller', 'admin'));
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE "public"."user_auth"
    DROP CONSTRAINT IF EXISTS "ck_user_auth_role";
ALTER TABLE "public"."user_auth"
    DROP COLUMN IF EXISTS "role";
-- +goose StatementEnd

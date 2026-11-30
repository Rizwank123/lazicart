#!/usr/bin/env bash
# Seed seller accounts, products and offers through the public API gateway.
#
# Usage:
#   scripts/seed-seller-demo.sh [seller-count]   create sellers, products and offers
#   scripts/seed-seller-demo.sh --list           list the last seeded data only
#
# Environment:
#   BASE_URL   gateway base URL (default http://localhost:7070)
#   PASSWORD   password used for every seeded account (default Seller@12345)
#   OUTPUT     JSON summary file (default scripts/seed-output.json)
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:7070}"
PASSWORD="${PASSWORD:-Seller@12345}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUTPUT="${OUTPUT:-$SCRIPT_DIR/seed-output.json}"
LIST_ONLY=false
SELLER_COUNT=3
if [[ "${1:-}" == "--list" ]]; then
  LIST_ONLY=true
elif [[ -n "${1:-}" ]]; then
  SELLER_COUNT="$1"
fi
RUN_ID="$(date +%s)"
IMAGE_DIR="$(mktemp -d)"
trap 'rm -rf "$IMAGE_DIR"' EXIT

if ! command -v jq >/dev/null 2>&1; then
  echo "jq is required" >&2
  exit 1
fi

request() {
  local method="$1" path="$2" body="${3:-}" token="${4:-}"
  local args=(-sS -X "$method" "$BASE_URL$path" -H "Content-Type: application/json" -w $'\n%{http_code}')
  [[ -n "$token" ]] && args+=(-H "Authorization: Bearer $token")
  [[ -n "$body" ]] && args+=(-d "$body")
  local response status payload
  response="$(curl "${args[@]}")"
  status="$(tail -n1 <<<"$response")"
  payload="$(sed '$d' <<<"$response")"
  if [[ "$status" -lt 200 || "$status" -ge 300 ]]; then
    echo "request failed: $method $path -> $status" >&2
    echo "$payload" >&2
    return 1
  fi
  printf '%s' "$payload"
}

upload_image() {
  local product_id="$1" token="$2" file="$3"
  local response status
  response="$(curl -sS -X POST "$BASE_URL/api/products/$product_id/images" \
    -H "Authorization: Bearer $token" \
    -F "file=@$file;type=image/png" \
    -w $'\n%{http_code}')"
  status="$(tail -n1 <<<"$response")"
  if [[ "$status" -lt 200 || "$status" -ge 300 ]]; then
    echo "image upload failed for $product_id -> $status" >&2
    sed '$d' <<<"$response" >&2
    return 1
  fi
  sed '$d' <<<"$response"
}

now_minus_hour="$(date -u -v-1H '+%Y-%m-%dT%H:%M:%SZ')"
now_plus_week="$(date -u -v+7d '+%Y-%m-%dT%H:%M:%SZ')"
now_plus_two_days="$(date -u -v+2d '+%Y-%m-%dT%H:%M:%SZ')"
now_plus_three_days="$(date -u -v+3d '+%Y-%m-%dT%H:%M:%SZ')"

declare -a SELLERS=()

create_seller() {
  local index="$1"
  local email="seller${index}.${RUN_ID}@example.com"
  local phone="90000${index}${RUN_ID: -6}"
  local business="Demo Store ${index}"

  request POST /api/auth/register "$(jq -nc \
    --arg email "$email" --arg phone "$phone" --arg password "$PASSWORD" \
    '{email: $email, phone: $phone, password: $password, first_name: "Demo", last_name: "Seller", address: {city: "Pune", state: "MH", country: "IN", pincode: "411001", coordinates: [73.8567, 18.5204]}}')" >/dev/null

  local login access_token
  login="$(request POST /api/auth/login "$(jq -nc --arg email "$email" --arg password "$PASSWORD" '{email: $email, password: $password}')")"
  access_token="$(jq -r '.data.access_token' <<<"$login")"

  local upgraded
  upgraded="$(request POST /api/auth/upgrade-role '' "$access_token")"
  access_token="$(jq -r '.data.access_token' <<<"$upgraded")"

  local profile seller_id
  profile="$(request POST /api/seller/profile "$(jq -nc \
    --arg name "$business" --arg desc "Seeded seller store for testing" \
    '{business_name: $name, description: $desc}')" "$access_token")"
  seller_id="$(jq -r '.data.id' <<<"$profile")"

  local product_ids=() offer_ids=()
  local index2=1
  while [[ $index2 -le 3 ]]; do
    local price=$((1000 + index * 100 + index2 * 50))
    local active=true
    [[ $index2 -eq 3 ]] && active=false
    local product
    product="$(request POST /api/seller/products "$(jq -nc \
      --arg name "${business} Product ${index2}" --argjson price "$price" --argjson active "$active" \
      '{name: $name, description: "Seeded product for API testing", price: $price, currency: "INR", brand: "DemoBrand", attributes: {color: "black", stock_label: "demo"}, is_active: $active}')" "$access_token")"
    product_ids+=("$(jq -r '.data.id' <<<"$product")")
    local image_file="$IMAGE_DIR/${business// /-}-${index2}.png"
    python3 "$SCRIPT_DIR/make-sample-image.py" "$image_file" \
      $((30 + index * 40)) $((90 + index2 * 30)) $((160 + index * 20))
    upload_image "${product_ids[-1]}" "$access_token" "$image_file" >/dev/null
    index2=$((index2 + 1))
  done

  local offer
  offer="$(request POST /api/seller/offers "$(jq -nc \
    --arg product "${product_ids[0]}" --arg start "$now_minus_hour" --arg end "$now_plus_week" \
    '{product_id: $product, title: "Launch offer", discount_type: "percentage", discount_value: 10, starts_at: $start, ends_at: $end, is_active: true}')" "$access_token")"
  offer_ids+=("$(jq -r '.data.id' <<<"$offer")")

  offer="$(request POST /api/seller/offers "$(jq -nc \
    --arg product "${product_ids[1]}" --arg start "$now_plus_two_days" --arg end "$now_plus_three_days" \
    '{product_id: $product, title: "Scheduled flash sale", discount_type: "fixed", discount_value: 100, starts_at: $start, ends_at: $end, is_active: true}')" "$access_token")"
  offer_ids+=("$(jq -r '.data.id' <<<"$offer")")

  SELLERS+=("$(jq -nc \
    --arg email "$email" --arg phone "$phone" --arg password "$PASSWORD" \
    --arg business "$business" --arg seller_id "$seller_id" --arg token "$access_token" \
    --argjson products "$(printf '%s\n' "${product_ids[@]}" | jq -Rsc 'split("\n") | map(select(. != ""))')" \
    --argjson offers "$(printf '%s\n' "${offer_ids[@]}" | jq -Rsc 'split("\n") | map(select(. != ""))')" \
    '{email: $email, phone: $phone, password: $password, business_name: $business, seller_id: $seller_id, access_token: $token, product_ids: $products, offer_ids: $offers}')")
}

if [[ "$LIST_ONLY" == false ]]; then
  echo "Seeding $SELLER_COUNT seller(s) through $BASE_URL"
  index=1
  while [[ $index -le $SELLER_COUNT ]]; do
    create_seller "$index"
    echo "  seller $index seeded"
    index=$((index + 1))
  done

  jq -n --argjson sellers "$(printf '%s\n' "${SELLERS[@]}" | jq -sc .)" \
    --arg base_url "$BASE_URL" \
    --arg generated_at "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" \
    '{base_url: $base_url, generated_at: $generated_at, sellers: $sellers}' >"$OUTPUT"
fi

if [[ ! -f "$OUTPUT" ]]; then
  echo "No seed output found at $OUTPUT" >&2
  exit 1
fi

echo
echo "=== Seller accounts ==="
jq -r '.sellers[] | "email: \(.email)\npassword: \(.password)\nphone: \(.phone)\nseller_id: \(.seller_id)\nproducts: \(.product_ids | join(", "))\noffers: \(.offer_ids | join(", "))\n"' "$OUTPUT"

echo "=== Seller products (per account) ==="
while read -r email token; do
  echo "-- $email"
  request GET "/api/seller/products?page=1&limit=100" '' "$token" \
    | jq -r '.data[] | "  \(.id)  \(.name)  price=\(.price) \(.currency)  active=\(.is_active)  sale_price=\(.sale_price // "-")  images=\(.images | length)  image=\((.images[0].image_url) // "-")"'
done < <(jq -r '.sellers[] | [.email, .access_token] | @tsv' "$OUTPUT")

echo "=== Seller offers (per account) ==="
while read -r email token; do
  echo "-- $email"
  request GET "/api/seller/offers?page=1&limit=100" '' "$token" \
    | jq -r '.data[] | "  \(.id)  \(.title)  product=\(.product_id)  \(.discount_type)=\(.discount_value)  active=\(.is_active)"'
done < <(jq -r '.sellers[] | [.email, .access_token] | @tsv' "$OUTPUT")

echo "=== Public catalog (active products) ==="
request GET "/api/products?page=1&limit=100" '' | jq -r '.data[] | "  \(.id)  \(.name)  price=\(.price)  sale_price=\(.sale_price // "-")  offer=\(.active_offer.title // "-")  image=\((.images[0].image_url) // "-")"'

echo
echo "Summary written to $OUTPUT"

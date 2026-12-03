import { Image } from "expo-image";
import { router, useLocalSearchParams } from "expo-router";
import { Heart, Star } from "lucide-react-native";
import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";

import { getApiError } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Screen } from "@/components/ui/screen";
import { ErrorState, LoadingState } from "@/components/ui/state-view";
import { Text } from "@/components/ui/text";
import { useAppTheme } from "@/hooks/use-app-theme";
import { useCartActions } from "@/hooks/use-cart";
import { useProduct } from "@/hooks/use-products";
import { useAuthStore } from "@/store/auth-store";
import { useWishlistStore } from "@/store/wishlist-store";
import type { Product } from "@/types/api";
import { averageRating, formatMoney, visibleReviews } from "@/utils/format";

export default function ProductDetailsScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { colors } = useAppTheme();
  const userId = useAuthStore((state) => state.userId);
  const isSignedIn = useAuthStore((state) => state.tokens !== null);
  const userResolved = useAuthStore((state) => state.userResolved);
  const { data: product, isLoading, isError, refetch } = useProduct(id);
  const add = useCartActions().add;
  const wished = useWishlistStore((state) => state.has(id));
  const toggle = useWishlistStore((state) => state.toggle);
  const [addError, setAddError] = useState<string | null>(null);

  if (isLoading) return <LoadingState label="Opening product" />;
  if (isError || !product) return <ErrorState body="Product details are unavailable." onRetry={refetch} />;

  const image = product.images?.[0]?.image_url || product.images?.[0]?.thumbnail_url;
  const reviews = visibleReviews(product.review);
  const average = averageRating(product.review);
  const salePrice = product.sale_price ?? product.price;
  const hasDiscount = salePrice < product.price;
  const discountPercent = hasDiscount ? Math.round(((product.price - salePrice) / product.price) * 100) : 0;

  async function addToCart(target: Product) {
    setAddError(null);
    try {
      await add.mutateAsync({
        product_id: target.id,
        quantity: 1,
        unit_price: target.sale_price ?? target.price,
        currency: target.currency,
      });
    } catch (err) {
      setAddError(getApiError(err, "Could not add the item to your cart"));
    }
  }

  return (
    <Screen>
      <View style={styles.media}>
        {image ? (
          <Image source={{ uri: image }} style={styles.image} contentFit="cover" />
        ) : (
          <View style={styles.imagePlaceholder} />
        )}
        {discountPercent > 0 && (
          <View style={styles.discountBadge}>
            <Text variant="caption" style={{ color: "#FFFFFF", fontWeight: "800" }}>
              {discountPercent}% off
            </Text>
          </View>
        )}
        <Pressable onPress={() => toggle(product.id)} style={styles.wish}>
          <Heart size={20} color={wished ? colors.danger : colors.muted} fill={wished ? colors.danger : "transparent"} />
        </Pressable>
      </View>
      <View style={styles.headerRow}>
        <View style={{ flex: 1 }}>
          <Text variant="subtitle" style={{ color: colors.primary, fontWeight: "800", marginBottom: 2 }}>
            {product.brand || "LahziCart"}
          </Text>
          <Text variant="display">{product.name}</Text>
          <View style={styles.ratingRow}>
            {[1, 2, 3, 4, 5].map((star) => (
              <Star key={star} size={14} color={star <= (average || 0) ? colors.accent : "#E0E0E0"} fill={star <= (average || 0) ? colors.accent : "transparent"} />
            ))}
            <Text variant="caption" style={{ color: colors.muted, marginLeft: 6 }}>
              {average ? average.toFixed(1) : "New"} · {product.review?.length ?? 0} ratings
            </Text>
          </View>
        </View>
        <View style={styles.priceBox}>
          {hasDiscount && (
            <Text variant="caption" style={{ color: colors.muted, textDecorationLine: "line-through", marginBottom: 2 }}>
              {formatMoney(product.price, product.currency)}
            </Text>
          )}
          <Text variant="title" style={{ color: colors.primary, fontWeight: "800" }}>
            {formatMoney(salePrice, product.currency)}
          </Text>
          {hasDiscount && (
            <Text variant="caption" style={{ color: "#1EB734", fontWeight: "800", marginTop: 2 }}>
              You save ₹{product.price - salePrice} ({discountPercent}% off)
            </Text>
          )}
          <Text variant="caption" style={{ color: colors.muted, marginTop: 6 }}>
            Delivery by tomorrow
          </Text>
        </View>
      </View>
      {!!product.active_offer && (
        <View style={styles.offerTag}>
          <Text variant="caption" style={{ color: colors.danger, fontWeight: "800" }}>
            {product.active_offer.title} is active
          </Text>
        </View>
      )}
      {!!product.description && (
        <View style={styles.section}>
          <Text variant="subtitle">About this product</Text>
          <Text style={{ color: colors.muted }}>{product.description}</Text>
        </View>
      )}
      {Object.keys(product.attributes ?? {}).length > 0 && (
        <Card style={styles.attributesCard}>
          <Text variant="subtitle">Product details</Text>
          {Object.entries(product.attributes).map(([key, value]) => (
            <View key={key} style={styles.attrRow}>
              <Text style={{ color: colors.muted }}>{key}</Text>
              <Text variant="label">{String(value)}</Text>
            </View>
          ))}
        </Card>
      )}
      <Button
        title={
          !isSignedIn
            ? "Sign in to buy"
            : userId
              ? "Add to cart"
              : userResolved
                ? "Cart unavailable"
                : "Preparing cart..."
        }
        loading={add.isPending}
        disabled={isSignedIn && !userId}
        onPress={() => {
          if (!isSignedIn) return router.push("/(auth)/login");
          if (!userId) return;
          void addToCart(product);
        }}
      />
      {!!addError && <Text variant="caption" style={{ color: colors.danger }}>{addError}</Text>}
      <Button title="Go to cart" variant="secondary" onPress={() => router.push("/(tabs)/cart")} />
      <View style={styles.section}>
        <Text variant="subtitle">Customer reviews</Text>
        {reviews.length ? (
          reviews.slice(0, 5).map((review) => (
            <Card key={review.id} style={styles.reviewCard}>
              <View style={styles.reviewHeader}>
                <Text variant="label">{review.rating}/5</Text>
                <Text style={{ color: colors.muted }}>{review.rating >= 4 ? "Great" : review.rating >= 3 ? "Good" : "Average"}</Text>
              </View>
              <Text style={{ color: colors.muted }}>{review.comment || "No comment"}</Text>
            </Card>
          ))
        ) : (
          <Text style={{ color: colors.muted }}>No reviews yet.</Text>
        )}
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  media: { height: 360, borderRadius: 12, overflow: "hidden", alignItems: "center", justifyContent: "center", marginBottom: 16, backgroundColor: "#F5F5F5" },
  image: { width: "100%", height: "100%" },
  imagePlaceholder: { width: "100%", height: "100%", backgroundColor: "#F5F5F5" },
  discountBadge: {
    position: "absolute",
    top: 10,
    left: 10,
    backgroundColor: "#1EB734",
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderRadius: 6,
    zIndex: 2,
  },
  wish: {
    position: "absolute",
    top: 10,
    right: 10,
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: "#FFFFFF",
    alignItems: "center",
    justifyContent: "center",
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: "#E0E0E0",
    zIndex: 2,
  },
  headerRow: { flexDirection: "row", gap: 12, marginBottom: 12 },
  ratingRow: { flexDirection: "row", alignItems: "center", gap: 4, marginTop: 4 },
  priceBox: { flex: 1, alignItems: "flex-end", gap: 2 },
  offerTag: { marginHorizontal: 20, marginBottom: 10, paddingHorizontal: 10, paddingVertical: 6, backgroundColor: "#FFF4E6", borderRadius: 8 },
  section: { marginHorizontal: 20, marginBottom: 12 },
  attributesCard: { marginHorizontal: 20, marginBottom: 12 },
  attrRow: { flexDirection: "row", justifyContent: "space-between", gap: 12, paddingVertical: 4 },
  reviewCard: { gap: 4, marginBottom: 10 },
  reviewHeader: { flexDirection: "row", justifyContent: "space-between", marginBottom: 4 },
});

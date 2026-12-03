import { Image } from "expo-image";
import { Heart, Star } from "lucide-react-native";
import { Pressable, StyleSheet, View } from "react-native";

import { Card } from "@/components/ui/card";
import { Text } from "@/components/ui/text";
import { useAppTheme } from "@/hooks/use-app-theme";
import { useWishlistStore } from "@/store/wishlist-store";
import type { Product } from "@/types/api";
import { averageRating, formatMoney } from "@/utils/format";

type Props = {
  product: Product;
  onPress: () => void;
};

export function ProductCard({ product, onPress }: Props) {
  const { colors } = useAppTheme();
  const wished = useWishlistStore((state) => state.has(product.id));
  const toggle = useWishlistStore((state) => state.toggle);
  const image = product.images?.[0]?.thumbnail_url || product.images?.[0]?.image_url;
  const avg = averageRating(product.review);
  const salePrice = product.sale_price ?? product.price;
  const hasDiscount = salePrice < product.price;
  const discountPercent = hasDiscount
    ? Math.round(((product.price - salePrice) / product.price) * 100)
    : 0;

  return (
    <Pressable onPress={onPress} style={styles.press}>
      <Card style={styles.card}>
        <View style={styles.imageWrap}>
          {hasDiscount && discountPercent > 0 && (
            <View style={styles.discountBadge}>
              <Text variant="caption" style={{ color: "#FFFFFF", fontWeight: "800" }}>
                {discountPercent}% off
              </Text>
            </View>
          )}
          {image ? (
            <Image source={{ uri: image }} style={styles.image} contentFit="cover" transition={180} />
          ) : (
            <View style={styles.imagePlaceholder} />
          )}
          <Pressable accessibilityRole="button" onPress={() => toggle(product.id)} style={styles.heart}>
            <Heart size={18} color={wished ? colors.danger : colors.muted} fill={wished ? colors.danger : "transparent"} />
          </Pressable>
        </View>
        <View style={styles.info}>
          {product.brand && (
            <Text variant="caption" style={{ color: colors.muted, fontWeight: "600" }}>
              {product.brand}
            </Text>
          )}
          <Text variant="subtitle" numberOfLines={2} style={styles.name}>{product.name}</Text>
          <View style={styles.priceRow}>
            {hasDiscount && (
              <Text variant="caption" style={{ color: colors.muted, textDecorationLine: "line-through" }}>
                {formatMoney(product.price, product.currency)}
              </Text>
            )}
            <Text variant="subtitle" style={styles.salePrice}>
              {formatMoney(salePrice, product.currency)}
            </Text>
            {hasDiscount && (
              <Text variant="caption" style={styles.discountText}>
                {discountPercent}% off
              </Text>
            )}
          </View>
          <View style={styles.bottomRow}>
            <View style={styles.rating}>
              {[1, 2, 3, 4, 5].map((star) => (
                <Star key={star} size={11} color={star <= (avg || 0) ? colors.accent : colors.border} fill={star <= (avg || 0) ? colors.accent : "transparent"} />
              ))}
              <Text variant="caption" style={{ color: colors.muted, marginLeft: 4 }}>
                {avg ? avg.toFixed(1) : "New"} · {product.review?.length ?? 0}
              </Text>
            </View>
            <Text variant="caption" style={{ color: colors.muted }}>
              Delivery by tomorrow
            </Text>
          </View>
        </View>
      </Card>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  press: { flex: 1 },
  card: {
    backgroundColor: "#FFFFFF",
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: "#E0E0E0",
    overflow: "hidden",
    marginBottom: 12,
  },
  imageWrap: { height: 190, position: "relative", alignItems: "center", justifyContent: "center", backgroundColor: "#F5F5F5" },
  image: { width: "100%", height: "100%" },
  imagePlaceholder: { width: "100%", height: "100%", backgroundColor: "#F5F5F5" },
  discountBadge: {
    position: "absolute",
    top: 8,
    left: 8,
    backgroundColor: "#1EB734",
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 4,
    zIndex: 2,
  },
  heart: {
    position: "absolute",
    top: 8,
    right: 8,
    width: 30,
    height: 30,
    borderRadius: 15,
    backgroundColor: "#FFFFFF",
    alignItems: "center",
    justifyContent: "center",
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: "#E0E0E0",
    zIndex: 2,
  },
  info: { padding: 12, gap: 4 },
  name: { fontSize: 14, fontWeight: "700", lineHeight: 20, color: "#212121" },
  priceRow: { flexDirection: "row", alignItems: "center", gap: 6, marginTop: 2 },
  salePrice: { fontSize: 16, fontWeight: "800", color: "#212121" },
  discountText: { fontSize: 13, fontWeight: "700", color: "#1EB734" },
  bottomRow: { flexDirection: "row", alignItems: "center", gap: 6, marginTop: 6 },
  rating: { flexDirection: "row", alignItems: "center", gap: 2 },
});

import { Image } from "expo-image";
import { ImageManipulator, SaveFormat } from "expo-image-manipulator";
import * as ImagePicker from "expo-image-picker";
import { router } from "expo-router";
import { useState } from "react";
import { Alert, Platform, Pressable, StyleSheet, Switch, View } from "react-native";

import { getApiError } from "@/api/client";
import type { UploadFile } from "@/api/endpoints";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Screen } from "@/components/ui/screen";
import { EmptyState, ErrorState, LoadingState } from "@/components/ui/state-view";
import { Text } from "@/components/ui/text";
import { useAppTheme } from "@/hooks/use-app-theme";
import { useRequireAuth } from "@/hooks/use-require-auth";
import { useSellerMutations, useSellerOffers, useSellerProducts, useSellerProfile } from "@/hooks/use-seller";
import { useAuthStore } from "@/store/auth-store";
import type { Product } from "@/types/api";
import { formatMoney } from "@/utils/format";
import { offerWindow } from "@/utils/offer-date";

type SellerTab = "products" | "offers";
type SellerForm = "none" | "product" | "offer";
type PickedImage = UploadFile;

export default function SellerDashboardScreen() {
  const { colors } = useAppTheme();
  const { ready, signedIn } = useRequireAuth();
  const role = useAuthStore((state) => state.role);
  const profileQuery = useSellerProfile();
  const profile = profileQuery.data;
  const productsQuery = useSellerProducts(Boolean(profile));
  const offersQuery = useSellerOffers(Boolean(profile));
  const mutations = useSellerMutations();
  const [tab, setTab] = useState<SellerTab>("products");
  const [form, setForm] = useState<SellerForm>("none");
  const [error, setError] = useState<string | null>(null);

  const [businessName, setBusinessName] = useState("");
  const [businessDescription, setBusinessDescription] = useState("");

  const [productName, setProductName] = useState("");
  const [productDescription, setProductDescription] = useState("");
  const [productPrice, setProductPrice] = useState("");
  const [productCurrency, setProductCurrency] = useState("INR");
  const [productBrand, setProductBrand] = useState("");
  const [productImage, setProductImage] = useState<PickedImage | null>(null);

  const [selectedProductID, setSelectedProductID] = useState("");
  const [offerTitle, setOfferTitle] = useState("");
  const [discountType, setDiscountType] = useState<"percentage" | "fixed">("percentage");
  const [discountValue, setDiscountValue] = useState("");
  const [offerStartsAt, setOfferStartsAt] = useState(today());
  const [offerEndsAt, setOfferEndsAt] = useState(todayAfterDays(7));

  if (!ready || !signedIn) return <LoadingState label="Checking your session" />;
  if (role !== "seller" && role !== "admin") {
    return (
      <Screen>
        <Text variant="display">Seller dashboard</Text>
        <Text style={{ color: colors.muted }}>Enable the seller role from your profile before managing products.</Text>
        <Button title="Back to profile" variant="secondary" onPress={() => router.replace("/(tabs)/profile")} />
      </Screen>
    );
  }
  if (profileQuery.isLoading) return <LoadingState label="Opening seller dashboard" />;
  if (profileQuery.isError) {
    return <ErrorState body="The seller service is unavailable." onRetry={profileQuery.refetch} />;
  }

  const products = productsQuery.data ?? [];
  const offers = offersQuery.data ?? [];
  const activeProducts = products.filter((product) => product.is_active).length;

  function selectTab(nextTab: SellerTab) {
    setTab(nextTab);
    setForm("none");
    setError(null);
    setProductImage(null);
  }

  function cancelForm() {
    setForm("none");
    setError(null);
    setProductImage(null);
  }

  async function createProfile() {
    setError(null);
    try {
      await mutations.createProfile.mutateAsync({ business_name: businessName.trim(), description: businessDescription.trim() || undefined });
      setBusinessName("");
      setBusinessDescription("");
    } catch (err) {
      setError(getApiError(err, "Could not create the seller profile"));
    }
  }

  async function createProduct() {
    setError(null);
    const price = Number(productPrice);
    if (!productName.trim() || !Number.isFinite(price) || price <= 0) {
      setError("Enter a product name and a valid price");
      return;
    }
    try {
      const product = await mutations.createProduct.mutateAsync({
        name: productName.trim(),
        description: productDescription.trim() || undefined,
        price,
        currency: productCurrency.trim().toUpperCase() || "INR",
        brand: productBrand.trim() || undefined,
      });
      if (productImage) {
        await mutations.uploadProductImage.mutateAsync({ productId: product.id, file: productImage });
      }
      setProductName("");
      setProductDescription("");
      setProductPrice("");
      setProductBrand("");
      setProductImage(null);
      setForm("none");
    } catch (err) {
      setError(getApiError(err, "Could not add the product"));
    }
  }

  async function createOffer() {
    setError(null);
    const value = Number(discountValue);
    const product = products.find((item) => item.id === selectedProductID);
    if (!selectedProductID || !product || !offerTitle.trim() || !Number.isFinite(value) || value <= 0) {
      setError("Choose a product, enter an offer title, and enter a valid discount");
      return;
    }
    if (discountType === "percentage" && value > 100) {
      setError("Percentage discounts must not exceed 100");
      return;
    }
    if (discountType === "fixed" && value > product.price) {
      setError("Fixed discounts must not exceed the product price");
      return;
    }
    try {
      const { startsAt, endsAt } = offerWindow(offerStartsAt, offerEndsAt);
      await mutations.createOffer.mutateAsync({
        product_id: selectedProductID,
        title: offerTitle.trim(),
        discount_type: discountType,
        discount_value: value,
        starts_at: startsAt,
        ends_at: endsAt,
      });
      setSelectedProductID("");
      setOfferTitle("");
      setDiscountValue("");
      setForm("none");
    } catch (err) {
      setError(getApiError(err, "Could not add the offer"));
    }
  }

  async function toggleProduct(product: Product, isActive: boolean) {
    setError(null);
    try {
      await mutations.setProductStatus.mutateAsync({ id: product.id, isActive });
    } catch (err) {
      setError(getApiError(err, "Could not update the product"));
    }
  }

  async function pickImage(): Promise<PickedImage | null> {
    const permission = await ImagePicker.requestMediaLibraryPermissionsAsync();
    if (!permission.granted) {
      setError("Photo library access is required to add a product image");
      return null;
    }
    const picked = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ["images"],
      quality: 0.9,
    });
    if (picked.canceled || !picked.assets?.length) return null;
    const source = picked.assets[0];

    if (Platform.OS === "web") {
      const pickedFile = source.file ? ((await source.file) as unknown as Blob | undefined) : undefined;
      const file = pickedFile ?? (await (await fetch(source.uri)).blob());
      return {
        uri: source.uri,
        name: source.fileName ?? "product-image.jpg",
        type: source.mimeType ?? file.type ?? "image/jpeg",
        file,
      };
    }

    const rendered = await ImageManipulator.manipulate(source.uri).renderAsync();
    const prepared = await rendered.saveAsync({ format: SaveFormat.JPEG, compress: 0.85 });
    return { uri: prepared.uri, name: "product-image.jpg", type: "image/jpeg" };
  }

  async function chooseProductImage() {
    setError(null);
    try {
      const image = await pickImage();
      if (image) setProductImage(image);
    } catch (err) {
      setError(getApiError(err, "Could not read the selected image"));
    }
  }

  async function addProductImage(product: Product) {
    setError(null);
    try {
      const image = await pickImage();
      if (!image) return;
      await mutations.uploadProductImage.mutateAsync({ productId: product.id, file: image });
    } catch (err) {
      setError(getApiError(err, "Could not add the product image"));
    }
  }

  async function toggleOffer(id: string, isActive: boolean) {
    setError(null);
    try {
      await mutations.setOfferStatus.mutateAsync({ id, isActive });
    } catch (err) {
      setError(getApiError(err, "Could not update the offer"));
    }
  }

  function removeOffer(id: string) {
    Alert.alert("Delete offer?", "This offer will no longer be shown to customers.", [
      { text: "Cancel", style: "cancel" },
      {
        text: "Delete",
        style: "destructive",
        onPress: async () => {
          setError(null);
          try {
            await mutations.deleteOffer.mutateAsync(id);
          } catch (err) {
            setError(getApiError(err, "Could not delete the offer"));
          }
        },
      },
    ]);
  }

  if (!profile) {
    return (
      <Screen>
        <Text variant="display">Seller dashboard</Text>
        <Text style={{ color: colors.muted }}>Create a seller profile to add products and offers.</Text>
        <Card style={styles.form}>
          <Input label="Business name" value={businessName} onChangeText={setBusinessName} placeholder="Your store name" />
          <Input
            label="Description"
            value={businessDescription}
            onChangeText={setBusinessDescription}
            placeholder="What do you sell?"
            multiline
            style={styles.multiline}
          />
          {!!error && <Text variant="caption" style={{ color: colors.danger }}>{error}</Text>}
          <Button title="Start selling" loading={mutations.createProfile.isPending} onPress={createProfile} />
        </Card>
      </Screen>
    );
  }

  return (
    <Screen>
      <View style={styles.header}>
        <Text variant="subtitle" style={{ color: colors.primary, fontWeight: "800" }}>
          {profile.business_name}
        </Text>
      </View>

      <View style={styles.stats}>
        <Stat label="Products" value={products.length} />
        <Stat label="Active" value={activeProducts} />
        <Stat label="Offers" value={offers.length} />
      </View>

      <View style={[styles.tabs, { backgroundColor: colors.surfaceMuted }]}>
        <TabButton label="Products" active={tab === "products"} onPress={() => selectTab("products")} />
        <TabButton label="Offers" active={tab === "offers"} onPress={() => selectTab("offers")} />
      </View>

      {form === "none" && (
        <Button
          title={tab === "products" ? "Add product" : "Add offer"}
          style={styles.addButton}
          onPress={() => setForm(tab === "products" ? "product" : "offer")}
        />
      )}

      {form === "product" && (
        <Card style={styles.form}>
          <Text variant="subtitle" style={{ color: colors.primary, fontWeight: "800", marginBottom: 10 }}>
            Add product
          </Text>
          <Input label="Name" value={productName} onChangeText={setProductName} placeholder="Product name" />
          <Input
            label="Description"
            value={productDescription}
            onChangeText={setProductDescription}
            placeholder="Product description"
            multiline
            style={styles.multiline}
          />
          <Input label="Price" value={productPrice} onChangeText={setProductPrice} keyboardType="decimal-pad" placeholder="0.00" />
          <Input label="Currency" value={productCurrency} onChangeText={setProductCurrency} autoCapitalize="characters" />
          <Input label="Brand" value={productBrand} onChangeText={setProductBrand} placeholder="Brand" />
          <Text variant="caption" style={{ color: colors.muted, fontWeight: "600" }}>Product image</Text>
          <View style={styles.imageField}>
            {productImage ? (
              <Image source={{ uri: productImage.uri }} style={styles.imagePreview} contentFit="cover" />
            ) : (
              <View style={[styles.imagePreview, styles.imagePlaceholder]} />
            )}
            <View style={styles.imageActions}>
              <Button
                title={productImage ? "Replace image" : "Choose image"}
                variant="secondary"
                onPress={chooseProductImage}
              />
              {productImage ? (
                <Button title="Remove" variant="ghost" onPress={() => setProductImage(null)} />
              ) : null}
            </View>
          </View>
          {!!error && <Text variant="caption" style={{ color: colors.danger }}>{error}</Text>}
          <Button
            title="Save product"
            loading={mutations.createProduct.isPending || mutations.uploadProductImage.isPending}
            onPress={createProduct}
          />
          <Button title="Cancel" variant="ghost" onPress={cancelForm} />
        </Card>
      )}

      {form === "offer" && (
        <Card style={styles.form}>
          <Text variant="subtitle" style={{ color: colors.primary, fontWeight: "800", marginBottom: 10 }}>
            Add offer
          </Text>
          <Text variant="caption" style={{ color: colors.muted, fontWeight: "600", marginBottom: 8 }}>Product</Text>
          <View style={styles.productOptions}>
            {products.length ? (
              products.map((product) => (
                <Pressable
                  key={product.id}
                  onPress={() => setSelectedProductID(product.id)}
                  style={[
                    styles.productOption,
                    {
                      backgroundColor: selectedProductID === product.id ? colors.primary : colors.surfaceMuted,
                      borderColor: selectedProductID === product.id ? colors.primary : colors.border,
                    },
                  ]}
                >
                  <Text variant="caption" style={{ color: selectedProductID === product.id ? "#FFFFFF" : colors.text }}>
                    {product.name} · {product.is_active ? "Active" : "Inactive"}
                  </Text>
                </Pressable>
              ))
            ) : (
              <Text variant="caption" style={{ color: colors.muted }}>Add a product before creating an offer.</Text>
            )}
          </View>
          <Input label="Offer title" value={offerTitle} onChangeText={setOfferTitle} placeholder="Weekend sale" />
          <Text variant="caption" style={{ color: colors.muted, fontWeight: "600", marginTop: 4 }}>Discount type</Text>
          <View style={styles.discountTypes}>
            <Pressable
              onPress={() => setDiscountType("percentage")}
              style={[styles.discountType, { backgroundColor: discountType === "percentage" ? colors.primary : colors.surfaceMuted, borderColor: discountType === "percentage" ? colors.primary : colors.border }]}
            >
              <Text variant="caption" style={{ color: discountType === "percentage" ? "#FFFFFF" : colors.text }}>Percentage</Text>
            </Pressable>
            <Pressable
              onPress={() => setDiscountType("fixed")}
              style={[styles.discountType, { backgroundColor: discountType === "fixed" ? colors.primary : colors.surfaceMuted, borderColor: discountType === "fixed" ? colors.primary : colors.border }]}
            >
              <Text variant="caption" style={{ color: discountType === "fixed" ? "#FFFFFF" : colors.text }}>Fixed amount</Text>
            </Pressable>
          </View>
          <Input
            label="Discount value"
            value={discountValue}
            onChangeText={setDiscountValue}
            keyboardType="decimal-pad"
            placeholder={discountType === "percentage" ? "10" : "100"}
          />
          <Input label="Starts on" value={offerStartsAt} onChangeText={setOfferStartsAt} placeholder="YYYY-MM-DD" />
          <Input label="Ends on" value={offerEndsAt} onChangeText={setOfferEndsAt} placeholder="YYYY-MM-DD" />
          {!!error && <Text variant="caption" style={{ color: colors.danger }}>{error}</Text>}
          <Button title="Save offer" loading={mutations.createOffer.isPending} onPress={createOffer} />
          <Button title="Cancel" variant="ghost" onPress={cancelForm} />
        </Card>
      )}

      {!!error && form === "none" && <Text variant="caption" style={{ color: colors.danger }}>{error}</Text>}

      {tab === "products" ? (
        productsQuery.isLoading ? (
          <LoadingState label="Loading products" />
        ) : productsQuery.isError ? (
          <ErrorState body="Seller products could not be loaded." onRetry={productsQuery.refetch} />
        ) : products.length ? (
          <View style={styles.list}>
            {products.map((product) => {
              const image = product.images?.find((item) => item.is_primary) ?? product.images?.[0];
              const imageUrl = image?.thumbnail_url || image?.image_url;
              return (
                <Card key={product.id} style={styles.rowCard}>
                  <Pressable onPress={() => addProductImage(product)} style={[styles.thumbWrap, { backgroundColor: colors.surfaceMuted }]}>
                    {imageUrl ? (
                      <Image source={{ uri: imageUrl }} style={styles.thumbImage} contentFit="cover" transition={180} />
                    ) : (
                      <View style={styles.thumbPlaceholder} />
                    )}
                  </Pressable>
                  <View style={styles.rowBody}>
                    <Text variant="subtitle">{product.name}</Text>
                    <Text variant="caption" style={{ color: colors.muted, fontWeight: "600" }}>
                      {formatMoney(product.price, product.currency)}
                    </Text>
                    <View style={styles.statusRow}>
                      <Switch
                        value={product.is_active}
                        disabled={mutations.setProductStatus.isPending}
                        onValueChange={(value) => toggleProduct(product, value)}
                        trackColor={{ false: colors.border, true: colors.primary }}
                        thumbColor={colors.primary}
                      />
                      <Text variant="caption" style={{ color: product.is_active ? colors.success : colors.muted, fontWeight: "700" }}>
                        {product.is_active ? "Active" : "Inactive"}
                      </Text>
                    </View>
                  </View>
                </Card>
              );
            })}
          </View>
        ) : (
          <EmptyState title="No products yet" body="Add your first product to start selling." />
        )
      ) : offersQuery.isLoading ? (
        <LoadingState label="Loading offers" />
      ) : offersQuery.isError ? (
        <ErrorState body="Seller offers could not be loaded." onRetry={offersQuery.refetch} />
      ) : offers.length ? (
        <View style={styles.list}>
          {offers.map((offer) => {
            const product = products.find((p) => p.id === offer.product_id);
            return (
              <Card key={offer.id} style={styles.rowCard}>
                <View style={styles.rowBody}>
                  <Text variant="subtitle">{offer.title}</Text>
                  <Text variant="caption" style={{ color: colors.muted }}>
                    {product ? product.name : "Unknown product"} ·{" "}
                    {offer.discount_type === "percentage"
                      ? `${offer.discount_value}%`
                      : formatMoney(offer.discount_value, product?.currency ?? "INR")}{" "}
                    off
                  </Text>
                  <Text variant="caption" style={{ color: colors.muted }}>
                    {offer.is_active ? "Enabled" : "Disabled"}
                  </Text>
                  <Button title="Delete" variant="ghost" loading={mutations.deleteOffer.isPending} onPress={() => removeOffer(offer.id)} />
                </View>
                <Switch
                  value={offer.is_active}
                  disabled={mutations.setOfferStatus.isPending}
                  onValueChange={(value) => toggleOffer(offer.id, value)}
                  trackColor={{ false: colors.border, true: colors.primary }}
                  thumbColor={colors.primary}
                />
              </Card>
            );
          })}
        </View>
      ) : (
        <EmptyState title="No offers yet" body="Create an offer to promote one of your products." />
      )}
    </Screen>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  const { colors } = useAppTheme();
  return (
    <Card style={styles.stat}>
      <Text variant="title" style={{ color: colors.text }}>{value}</Text>
      <Text variant="caption" style={{ color: colors.muted, fontWeight: "700" }}>{label}</Text>
    </Card>
  );
}

function TabButton({ label, active, onPress }: { label: string; active: boolean; onPress: () => void }) {
  const { colors } = useAppTheme();
  return (
    <Pressable onPress={onPress} style={[styles.tabButton, active && { backgroundColor: colors.surface, borderColor: colors.primary }]}>
      <Text variant="label" style={{ color: active ? colors.primary : colors.muted, fontWeight: "800" }}>{label}</Text>
    </Pressable>
  );
}

function today() {
  return localDateString(new Date());
}

function todayAfterDays(days: number) {
  const date = new Date();
  date.setDate(date.getDate() + days);
  return localDateString(date);
}

function localDateString(date: Date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

const styles = StyleSheet.create({
  header: { marginBottom: 16 },
  stats: { flexDirection: "row", gap: 10, marginBottom: 16 },
  stat: { flex: 1, alignItems: "center", paddingVertical: 14, borderRadius: 10, borderWidth: StyleSheet.hairlineWidth, borderColor: "#E0E0E0" },
  tabs: { flexDirection: "row", paddingHorizontal: 10, marginBottom: 14 },
  tabButton: {
    flex: 1,
    alignItems: "center",
    paddingVertical: 10,
    borderRadius: 8,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: "#E0E0E0",
    marginHorizontal: 4,
  },
  addButton: { marginBottom: 14 },
  form: { padding: 16, gap: 12 },
  multiline: { minHeight: 88, textAlignVertical: "top" },
  imageField: { flexDirection: "row", alignItems: "center", gap: 10 },
  imagePreview: { width: 96, height: 96, borderRadius: 10, overflow: "hidden" },
  imagePlaceholder: { backgroundColor: "#F5F5F5", width: "100%", height: "100%" },
  imageActions: { flex: 1, gap: 8 },
  productOptions: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  productOption: { paddingHorizontal: 12, paddingVertical: 10, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth },
  discountTypes: { flexDirection: "row", gap: 8 },
  discountType: { flex: 1, alignItems: "center", paddingVertical: 10, borderRadius: 8, borderWidth: StyleSheet.hairlineWidth },
  list: { gap: 10 },
  rowCard: { flexDirection: "row", alignItems: "center", gap: 10 },
  thumbWrap: { width: 88, height: 88, borderRadius: 10, alignItems: "center", justifyContent: "center", overflow: "hidden", borderWidth: StyleSheet.hairlineWidth },
  thumbImage: { width: "100%", height: "100%" },
  thumbPlaceholder: { width: "100%", height: "100%", backgroundColor: "#E0E0E0" },
  rowBody: { flex: 1, gap: 4 },
  statusRow: { flexDirection: "row", alignItems: "center", justifyContent: "space-between" },
});

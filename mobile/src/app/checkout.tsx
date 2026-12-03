import { router } from "expo-router";
import * as WebBrowser from "expo-web-browser";
import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";

import { getApiError } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Screen } from "@/components/ui/screen";
import { EmptyState, ErrorState, LoadingState } from "@/components/ui/state-view";
import { Text } from "@/components/ui/text";
import { useAppTheme } from "@/hooks/use-app-theme";
import { useCart, useCartActions } from "@/hooks/use-cart";
import { useCreateCheckout } from "@/hooks/use-orders";
import { useRequireAuth } from "@/hooks/use-require-auth";
import { useCheckoutStore } from "@/store/checkout-store";
import { cartCurrencies, formatMoney, totalsByCurrency, unitCount } from "@/utils/format";

type PaymentMethod = "cod" | "razorpay";

export default function CheckoutScreen() {
  const { colors } = useAppTheme();
  const { data: cart, isLoading, isError, refetch } = useCart();
  const clear = useCartActions().clear;
  const checkout = useCreateCheckout();
  const { address, setAddress } = useCheckoutStore();
  const { signedIn } = useRequireAuth();
  const [error, setError] = useState<string | null>(null);
  const [warning, setWarning] = useState<string | null>(null);
  const [createdOrderId, setCreatedOrderId] = useState<string | null>(null);
  const [razorpayOrder, setRazorpayOrder] = useState<{ id: string; key_id: string; amount: number; currency: string } | null>(null);
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod>("cod");
  const items = cart?.items ?? [];
  const totals = totalsByCurrency(items);
  const currencies = cartCurrencies(items);
  const mixedCurrencies = currencies.length > 1;

  const addressComplete = Boolean(
    String(address.city ?? "").trim() &&
      String(address.state ?? "").trim() &&
      String(address.country ?? "").trim() &&
      String(address.pincode ?? "").trim(),
  );

  if (!signedIn) return <LoadingState label="Checking your session" />;
  if (isLoading) return <LoadingState label="Preparing checkout" />;
  if (isError) return <ErrorState body="The cart service is unavailable." onRetry={refetch} />;
  if (!items.length) return <EmptyState title="Nothing to checkout" body="Add something to your cart first." />;

  async function placeOrder() {
    setError(null);
    setWarning(null);
    setCreatedOrderId(null);
    setRazorpayOrder(null);
    try {
      const result = await checkout.mutateAsync({ address, items, paymentMethod });
      if (result.paymentMethod === "razorpay" && result.razorpayOrder) {
        setCreatedOrderId(result.order.id);
        setRazorpayOrder({
          id: result.razorpayOrder.id,
          key_id: result.razorpayOrder.key_id,
          amount: result.razorpayOrder.amount,
          currency: result.razorpayOrder.currency,
        });
        return;
      }
      try {
        await clear.mutateAsync();
      } catch (err) {
        setWarning(`Your order was placed, but the cart could not be cleared: ${getApiError(err)}`);
        setCreatedOrderId(result.order.id);
        return;
      }
      router.replace(`/order/${result.order.id}`);
    } catch (err) {
      setError(getApiError(err, "Checkout failed"));
    }
  }

  async function payWithRazorpay() {
    if (!razorpayOrder) return;
    setError(null);
    try {
      await WebBrowser.openBrowserAsync(
        `https://checkout.razorpay.com/v1/checkout.js?order_id=${razorpayOrder.id}&key=${razorpayOrder.key_id}&amount=${Math.round(razorpayOrder.amount * 100)}&currency=${razorpayOrder.currency}&name=LahziCart&description=Order%20${razorpayOrder.id}`,
      );
      try {
        await clear.mutateAsync();
      } catch (err) {
        setWarning(`Payment completed, but the cart could not be cleared: ${getApiError(err)}`);
      }
      router.replace(`/order/${createdOrderId ?? ""}`);
    } catch (err) {
      setError(getApiError(err, "Razorpay payment failed"));
    }
  }

  return (
    <Screen>
      <Text variant="display">Checkout</Text>
      <Card style={styles.section}>
        <Text variant="subtitle">Delivery address</Text>
        <Input label="City" value={String(address.city ?? "")} onChangeText={(city) => setAddress({ ...address, city })} />
        <Input label="State" value={String(address.state ?? "")} onChangeText={(state) => setAddress({ ...address, state })} />
        <Input label="Country" value={String(address.country ?? "")} onChangeText={(country) => setAddress({ ...address, country })} />
        <Input label="Pincode" keyboardType="number-pad" value={String(address.pincode ?? "")} onChangeText={(pincode) => setAddress({ ...address, pincode })} />
        {!addressComplete && (
          <Text variant="caption" style={{ color: colors.muted }}>
            City, state, country and pincode are required to place the order.
          </Text>
        )}
      </Card>
      <Card style={styles.section}>
        <Text variant="subtitle">Payment method</Text>
        <View style={styles.paymentOptions}>
          <PressablePaymentOption
            value="cod"
            selected={paymentMethod === "cod"}
            onPress={() => setPaymentMethod("cod")}
            title="Cash on Delivery"
            subtitle="Pay cash when your order is delivered"
          />
          <PressablePaymentOption
            value="razorpay"
            selected={paymentMethod === "razorpay"}
            onPress={() => setPaymentMethod("razorpay")}
            title="Razorpay"
            subtitle="Pay online with card, UPI, net banking or wallet"
          />
        </View>
        <View style={styles.row}><Text style={{ color: colors.muted }}>Items</Text><Text variant="label">{unitCount(items)}</Text></View>
        {totals.map((entry) => (
          <View key={entry.currency} style={styles.row}>
            <Text style={{ color: colors.muted }}>Total</Text>
            <Text variant="title">{formatMoney(entry.total, entry.currency)}</Text>
          </View>
        ))}
      </Card>
      {mixedCurrencies && (
        <Text variant="caption" style={{ color: colors.danger }}>
          This cart mixes {currencies.join(" and ")}. Remove the items you do not want to order before checking out.
        </Text>
      )}
      {!!error && <Text variant="caption" style={{ color: colors.danger }}>{error}</Text>}
      {!!warning && <Text variant="caption" style={{ color: colors.muted }}>{warning}</Text>}
      {!!razorpayOrder && (
        <Card style={styles.section}>
          <Text variant="subtitle">Complete payment</Text>
          <Text variant="caption" style={{ color: colors.muted }}>
            Pay {formatMoney(razorpayOrder.amount, razorpayOrder.currency)} using Razorpay
          </Text>
          <Button
            title="Pay with Razorpay"
            loading={checkout.isPending}
            onPress={payWithRazorpay}
          />
        </Card>
      )}
      {!razorpayOrder && (
        <Button
          title={
            paymentMethod === "cod" ? "Place order (Cash on Delivery)" : "Place order (Razorpay)"
          }
          loading={checkout.isPending}
          disabled={!addressComplete || mixedCurrencies}
          onPress={placeOrder}
        />
      )}
      {!!createdOrderId && (
        <Button title="View my order" variant="secondary" onPress={() => router.replace(`/order/${createdOrderId}`)} />
      )}
    </Screen>
  );
}

function PressablePaymentOption({
  value,
  selected,
  onPress,
  title,
  subtitle,
}: {
  value: string;
  selected: boolean;
  onPress: () => void;
  title: string;
  subtitle: string;
}) {
  const { colors } = useAppTheme();
  return (
    <Pressable
      onPress={onPress}
      style={[
        styles.paymentOption,
        selected && { borderColor: colors.primary, backgroundColor: "#EAF3FF" },
      ]}
    >
      <View style={styles.paymentOptionContent}>
        <Text variant="subtitle" style={{ color: selected ? colors.primary : colors.text, fontWeight: "700" }}>
          {title}
        </Text>
        <Text variant="caption" style={{ color: colors.muted }}>{subtitle}</Text>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  section: { gap: 12, marginTop: 16 },
  row: { flexDirection: "row", justifyContent: "space-between", gap: 12 },
  paymentOptions: { gap: 10 },
  paymentOption: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    padding: 14,
    borderRadius: 10,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: "#E0E0E0",
    backgroundColor: "#FFFFFF",
  },
  paymentOptionContent: { flex: 1, gap: 2 },
});

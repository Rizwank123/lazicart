import { isAxiosError } from "axios";

import { api, unwrap, unwrapVoid } from "@/api/client";
import type {
  ApiResponse,
  Address,
  AuthTokens,
  AuthUser,
  Cart,
  InventoryItem,
  Notification,
  Order,
  Payment,
  Product,
  ProductImage,
  ProductOffer,
  RazorpayOrder,
  RegisterPayload,
  Review,
  Seller,
  Shipment,
  UpdateUserPayload,
  User,
  UUID,
} from "@/types/api";

/**
 * A file that is about to be uploaded.
 *
 * `file` holds the browser File/Blob and is only set on web. React Native
 * uploads the `uri`, `name` and `type` descriptor instead.
 */
export type UploadFile = {
  uri: string;
  name: string;
  type: string;
  file?: Blob;
};

export const authApi = {
  register: (payload: RegisterPayload) => unwrap<AuthUser>(api.post<ApiResponse<AuthUser>>("/api/auth/register", payload)),
  login: (email: string, password: string) =>
    unwrap<AuthTokens>(api.post<ApiResponse<AuthTokens>>("/api/auth/login", { email, password })),
  sendOtp: (phone: string) => unwrapVoid(api.post<ApiResponse<null>>("/api/auth/send-otp", undefined, { params: { phone } })),
  loginWithPhone: (phone: string, otp: string) =>
    unwrap<AuthTokens>(api.post<ApiResponse<AuthTokens>>("/api/auth/login-with-phone", { phone, otp })),
  refresh: (refreshToken: string) =>
    unwrap<AuthTokens>(api.post<ApiResponse<AuthTokens>>("/api/auth/refresh-token", undefined, { params: { refresh_token: refreshToken } })),
  upgradeToSeller: () => unwrap<AuthTokens>(api.post<ApiResponse<AuthTokens>>("/api/auth/upgrade-role")),
  logout: (jti: string) => unwrapVoid(api.get<ApiResponse<null>>("/api/auth/logout", { params: { jti } })),
};

export const userApi = {
  byId: (id: UUID, timeout?: number) =>
    unwrap<User>(api.get<ApiResponse<User>>(`/api/users/${id}`, timeout ? { timeout } : undefined)),
  byEmail: (email: string) => unwrap<User>(api.get<ApiResponse<User>>("/api/users/email", { params: { email } })),
  byPhone: (phone: string) => unwrap<User>(api.get<ApiResponse<User>>("/api/users/phone", { params: { phone } })),
  update: (id: UUID, payload: UpdateUserPayload) => unwrap<User>(api.put<ApiResponse<User>>(`/api/users/${id}`, payload)),
};

export const productApi = {
  list: (page = 1, limit = 20) =>
    api.get<ApiResponse<Product[]>>(
      "/api/products",
      { params: { page, limit } },
    ),
  detail: (id: UUID) => unwrap<Product>(api.get<ApiResponse<Product>>(`/api/products/${id}`)),
  reviews: (id: UUID) => unwrap<Review[]>(api.get<ApiResponse<Review[]>>(`/api/products/${id}/reviews`)),
  addReview: (payload: { product_id: UUID; user_id: UUID; rating: number; comment?: string }) =>
    unwrap<Product>(api.post<ApiResponse<Product>>("/api/products/reviews", payload)),
  uploadImage: (productId: UUID, file: UploadFile) => {
    const form = new FormData();
    // On the web the browser only accepts a real File/Blob, while React
    // Native expects a file descriptor object. The platform picks the right
    // representation from the picked asset.
    const part = file.file ?? ({ uri: file.uri, name: file.name, type: file.type } as unknown as Blob);
    form.append("file", part, file.name);
    return unwrap<ProductImage>(
      api.post<ApiResponse<ProductImage>>(`/api/products/${productId}/images`, form, {
        // Axios drops this header in the browser and React Native replaces it
        // with the multipart content type that carries the boundary.
        headers: { "Content-Type": "multipart/form-data" },
        timeout: 60_000,
      }),
    );
  },
};

export const sellerApi = {
  profile: async (): Promise<Seller | null> => {
    try {
      return await unwrap<Seller>(api.get<ApiResponse<Seller>>("/api/seller/profile"));
    } catch (error) {
      if (isAxiosError(error) && error.response?.status === 404) return null;
      throw error;
    }
  },
  createProfile: (payload: { business_name: string; description?: string }) =>
    unwrap<Seller>(api.post<ApiResponse<Seller>>("/api/seller/profile", payload)),
  products: (page = 1, limit = 50) =>
    api.get<ApiResponse<Product[]>>("/api/seller/products", { params: { page, limit } }),
  createProduct: (payload: {
    name: string;
    description?: string;
    price: number;
    currency: string;
    brand?: string;
    attributes?: Record<string, unknown>;
    is_active?: boolean;
  }) => unwrap<Product>(api.post<ApiResponse<Product>>("/api/seller/products", payload)),
  setProductStatus: (id: UUID, isActive: boolean) =>
    unwrap<Product>(api.patch<ApiResponse<Product>>(`/api/seller/products/${id}/status`, { is_active: isActive })),
  offers: (page = 1, limit = 50) =>
    api.get<ApiResponse<ProductOffer[]>>("/api/seller/offers", { params: { page, limit } }),
  createOffer: (payload: {
    product_id: UUID;
    title: string;
    discount_type: "percentage" | "fixed";
    discount_value: number;
    starts_at: string;
    ends_at: string;
    is_active?: boolean;
  }) => unwrap<ProductOffer>(api.post<ApiResponse<ProductOffer>>("/api/seller/offers", payload)),
  setOfferStatus: (id: UUID, isActive: boolean) =>
    unwrap<ProductOffer>(api.patch<ApiResponse<ProductOffer>>(`/api/seller/offers/${id}/status`, { is_active: isActive })),
  deleteOffer: (id: UUID) => unwrapVoid(api.delete<ApiResponse<null>>(`/api/seller/offers/${id}`)),
};

export const inventoryApi = {
  byProduct: (productId: UUID) => unwrap<InventoryItem>(api.get<ApiResponse<InventoryItem>>(`/api/inventory/products/${productId}`)),
};

export const cartApi = {
  get: (userId: UUID) => unwrap<Cart>(api.get<ApiResponse<Cart>>(`/api/carts/${userId}`)),
  addItem: (payload: { user_id: UUID; product_id: UUID; quantity: number; unit_price: number; currency: string }) =>
    unwrap<Cart>(api.post<ApiResponse<Cart>>("/api/carts/items", payload)),
  updateItem: (itemId: UUID, quantity: number) => unwrapVoid(api.put<ApiResponse<null>>(`/api/carts/items/${itemId}`, { quantity })),
  removeItem: (itemId: UUID) => unwrapVoid(api.delete<ApiResponse<null>>(`/api/carts/items/${itemId}`)),
  clear: (userId: UUID) => unwrapVoid(api.delete<ApiResponse<null>>(`/api/carts/${userId}`)),
};

export const orderApi = {
  create: (
    payload: {
      user_id: UUID;
      currency: string;
      shipping_address: Address;
      items: { product_id: UUID; quantity: number; unit_price: number }[];
    },
    idempotencyKey?: string,
  ) =>
    unwrap<Order>(
      api.post<ApiResponse<Order>>("/api/orders", payload, idempotencyKey ? { headers: { "Idempotency-Key": idempotencyKey } } : undefined),
    ),
  byId: (id: UUID) => unwrap<Order>(api.get<ApiResponse<Order>>(`/api/orders/${id}`)),
  byUser: (userId: UUID, page = 1, limit = 20) =>
    unwrap<Order[]>(api.get<ApiResponse<Order[]>>(`/api/orders/users/${userId}`, { params: { page, limit } })),
  cancel: (id: UUID) => unwrapVoid(api.post<ApiResponse<null>>(`/api/orders/${id}/cancel`)),
};

export const paymentApi = {
  create: (payload: { order_id: UUID; user_id: UUID; amount: number; currency: string; provider: string; razorpay_receipt?: string }, idempotencyKey?: string) =>
    unwrap<Payment>(
      api.post<ApiResponse<Payment>>("/api/payments", payload, idempotencyKey ? { headers: { "Idempotency-Key": idempotencyKey } } : undefined),
    ),
  byOrder: (orderId: UUID) => unwrap<Payment>(api.get<ApiResponse<Payment>>(`/api/payments/orders/${orderId}`)),
  createRazorpayOrder: (payload: { order_id: UUID; amount: number; currency: string; razorpay_receipt?: string }) =>
    unwrap<RazorpayOrder>(api.post<ApiResponse<RazorpayOrder>>("/api/payments/razorpay/order", payload)),
  verifyRazorpayPayment: (payload: { order_id: string; payment_id: string; signature: string }) =>
    unwrap<{ success: boolean }>(api.post<ApiResponse<{ success: boolean }>>("/api/payments/razorpay/verify", payload)),
};

export const notificationApi = {
  byUser: (userId: UUID, page = 1, limit = 20) =>
    unwrap<Notification[]>(api.get<ApiResponse<Notification[]>>(`/api/notifications/users/${userId}`, { params: { page, limit } })),
};

export const deliveryApi = {
  byOrder: (orderId: UUID) => unwrap<Shipment>(api.get<ApiResponse<Shipment>>(`/api/deliveries/orders/${orderId}`)),
  byUser: (userId: UUID, page = 1, limit = 20) =>
    unwrap<Shipment[]>(api.get<ApiResponse<Shipment[]>>(`/api/deliveries/users/${userId}`, { params: { page, limit } })),
};

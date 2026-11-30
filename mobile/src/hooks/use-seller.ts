import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { sellerApi, productApi } from "@/api/endpoints";
import { useAuthStore } from "@/store/auth-store";
import type { Product, ProductOffer } from "@/types/api";

const sellerPageSize = 100;

export function useSellerProfile() {
  const authId = useAuthStore((state) => state.authId);
  const role = useAuthStore((state) => state.role);
  const enabled = Boolean(authId && (role === "seller" || role === "admin"));
  return useQuery({
    queryKey: ["seller", authId, "profile"],
    queryFn: sellerApi.profile,
    enabled,
    retry: 1,
  });
}

export function useSellerProducts(enabled: boolean) {
  const authId = useAuthStore((state) => state.authId);
  return useQuery({
    queryKey: ["seller", authId, "products"],
    queryFn: async () => {
      const products: Product[] = [];
      let page = 1;
      let total = Number.POSITIVE_INFINITY;
      while (products.length < total) {
        const response = await sellerApi.products(page, sellerPageSize);
        const pageProducts = response.data.data ?? [];
        products.push(...pageProducts);
        total = response.data.pagination?.total ?? products.length;
        if (pageProducts.length === 0) break;
        page += 1;
      }
      return products;
    },
    enabled: enabled && Boolean(authId),
  });
}

export function useSellerOffers(enabled: boolean) {
  const authId = useAuthStore((state) => state.authId);
  return useQuery({
    queryKey: ["seller", authId, "offers"],
    queryFn: async () => {
      const offers: ProductOffer[] = [];
      let page = 1;
      let total = Number.POSITIVE_INFINITY;
      while (offers.length < total) {
        const response = await sellerApi.offers(page, sellerPageSize);
        const pageOffers = response.data.data ?? [];
        offers.push(...pageOffers);
        total = response.data.pagination?.total ?? offers.length;
        if (pageOffers.length === 0) break;
        page += 1;
      }
      return offers;
    },
    enabled: enabled && Boolean(authId),
  });
}

export function useSellerMutations() {
  const queryClient = useQueryClient();
  const invalidateSeller = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["seller"] }),
      queryClient.invalidateQueries({ queryKey: ["products"] }),
      queryClient.invalidateQueries({ queryKey: ["product"] }),
    ]);
  };

  const createProfile = useMutation({
    mutationFn: sellerApi.createProfile,
    onSuccess: invalidateSeller,
  });
  const createProduct = useMutation({
    mutationFn: sellerApi.createProduct,
    onSuccess: invalidateSeller,
  });
  const setProductStatus = useMutation({
    mutationFn: ({ id, isActive }: { id: string; isActive: boolean }) => sellerApi.setProductStatus(id, isActive),
    onSuccess: invalidateSeller,
  });
  const createOffer = useMutation({
    mutationFn: sellerApi.createOffer,
    onSuccess: invalidateSeller,
  });
  const setOfferStatus = useMutation({
    mutationFn: ({ id, isActive }: { id: string; isActive: boolean }) => sellerApi.setOfferStatus(id, isActive),
    onSuccess: invalidateSeller,
  });
  const deleteOffer = useMutation({
    mutationFn: sellerApi.deleteOffer,
    onSuccess: invalidateSeller,
  });

  const uploadProductImage = useMutation({
    mutationFn: ({ productId, file }: { productId: string; file: { uri: string; name: string; type: string } }) =>
      productApi.uploadImage(productId, file),
    onSuccess: invalidateSeller,
  });

  return {
    createProfile,
    createProduct,
    setProductStatus,
    createOffer,
    setOfferStatus,
    deleteOffer,
    uploadProductImage,
  };
}

import { cartLabel, cartRetry, cartTotal } from "./cart";

test("cartTotal", () => {
  expect(cartTotal).toBeDefined();
});

test("cartLabel", () => {
  expect(cartLabel).toBeDefined();
});

test("cartRetry", () => {
  expect(cartRetry).toBeDefined();
});

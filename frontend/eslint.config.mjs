import nextVitals from "eslint-config-next/core-web-vitals";
import nextTypescript from "eslint-config-next/typescript";

const eslintConfig = [
  {
    ignores: [
      "node_modules/**",
      ".next/**",
      "out/**",
      "coverage/**",
      "next-env.d.ts",
      "npm-install.log",
      "lint.log",
      "test-coverage.log",
      "build.log",
    ],
  },
  ...nextVitals,
  ...nextTypescript,
  {
    files: ["**/*.test.ts", "**/*.test.tsx", "vitest.config.ts"],
    rules: {
      "@next/next/no-html-link-for-pages": "off",
    },
  },
];

export default eslintConfig;

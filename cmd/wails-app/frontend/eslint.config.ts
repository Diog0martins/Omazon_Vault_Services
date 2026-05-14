import js from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";
import pluginReact from "eslint-plugin-react";
import { defineConfig } from "eslint/config";

export default defineConfig([
  {
    ignores: [
      "dist/**/*",
      "wailsjs/**/*",
      "node_modules/**/*"
    ]
  },
  
  js.configs.recommended,
  ...tseslint.configs.recommended,
  pluginReact.configs.flat.recommended,
  pluginReact.configs.flat["jsx-runtime"],

  {
    files: ["**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"],
    languageOptions: { 
      globals: globals.browser 
    },
    settings: {
      react: {
        version: "18.3" 
      }
    },
    rules: {
      "react/prop-types": "off", 
      "@typescript-eslint/no-explicit-any": "warn",
      "react/react-in-jsx-scope": "off" 
    }
  }
]);

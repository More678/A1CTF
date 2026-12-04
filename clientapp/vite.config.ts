import { reactRouter } from "@react-router/dev/vite";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vite";
import tsconfigPaths from "vite-tsconfig-paths";
import { resolve } from 'path'
import devtoolsJson from 'vite-plugin-devtools-json';
import ViteWebfontDownload from 'vite-plugin-webfont-dl';
import oxlintPlugin from 'vite-plugin-oxlint';
import viteCompression from 'vite-plugin-compression';

export default defineConfig({
  define: {
    // 每次构建不同，拼到语言文件地址上，避免浏览器继续用旧版本的翻译
    __BUILD_ID__: JSON.stringify(Date.now().toString(36)),
  },
  resolve: {
    alias: {
      "@": resolve(__dirname, '/'),
    },
  },
  server: {
    proxy: {
      "/api": {
        target: "http://localhost:7777",
        ws: true,
      },
    },
    hmr: {
      overlay: true,
    }
  },
  css: {
    devSourcemap: true,
  },
  plugins: [
    // 评测脚本模板是给出题人插入的独立脚本，judge 函数由后端调用，不参与前端 lint
    oxlintPlugin({ ignorePattern: 'utils/judgeScriptTemplates/**' }),
    tailwindcss(),
    devtoolsJson(),
    reactRouter(),
    tsconfigPaths(),
    ViteWebfontDownload([
      'https://fonts.googleapis.com/css2?family=JetBrains+Mono:ital,wght@0,100..800;1,100..800&display=swap',
      'https://fonts.googleapis.com/css2?family=Inter:ital,opsz,wght@0,14..32,100..900;1,14..32,100..900&display=swap'
    ], { injectAsStyleTag: true, async: false }),
    viteCompression({
      algorithm: 'gzip',
      ext: '.gz',
      deleteOriginFile: false,
      filter: (file) => /\.(js|css|html|svg|json|txt|xml|ico|webmanifest|woff2)$/i.test(file),
    }),
    viteCompression({
      algorithm: 'brotliCompress',
      ext: '.br',
      deleteOriginFile: false,
      filter: (file) => /\.(js|css|html|svg|json|txt|xml|ico|webmanifest|woff2)$/i.test(file),
    }),
  ],
  build: {
    rollupOptions: {
      output: {
        assetFileNames: (chunkInfo: any) => chunkInfo.name === 'webfonts.css' ? 'assets/webfonts.css' : 'assets/[name]-[hash].[ext]',
      },
    },
  },
});

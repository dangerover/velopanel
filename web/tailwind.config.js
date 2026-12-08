/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        panel: {
          bg: '#090d16',
          surface: '#0f1623',
          card: '#131c2e',
          border: '#1e2b45',
        },
      },
    },
  },
  plugins: [],
}

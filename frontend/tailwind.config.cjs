/** Material Design 3 colour roles. Primary actions use primary, overdue loans
 *  use error, and things needing attention use warning. */
module.exports = {
  content: ['./index.html', './src/**/*.{js,svelte}'],
  theme: {
    extend: {
      colors: {
        m3: {
          primary: '#005AC1',
          'on-primary': '#FFFFFF',
          'primary-container': '#D8E2FF',
          'on-primary-container': '#001A41',
          'secondary-container': '#DBE2F9',
          'on-secondary-container': '#141B2C',
          success: '#006D3B',
          'success-container': '#B4F1C4',
          'on-success-container': '#00210E',
          warning: '#7D5700',
          'warning-container': '#FFDEAA',
          'on-warning-container': '#281900',
          error: '#BA1A1A',
          'on-error': '#FFFFFF',
          'error-container': '#FFDAD6',
          'on-error-container': '#410002',
          surface: '#F9F9FF',
          'surface-container-lowest': '#FFFFFF',
          'surface-container': '#EDEDF4',
          'surface-container-high': '#E2E2E9',
          'on-surface': '#191B20',
          'on-surface-variant': '#44474F',
          outline: '#75777F',
          'outline-variant': '#C5C6D0',
        },
      },
      fontFamily: {
        sans: ['"BIZ UDPGothic"', '"Yu Gothic UI"', '"Meiryo UI"', 'system-ui', 'sans-serif'],
      },
    },
  },
  plugins: [],
}

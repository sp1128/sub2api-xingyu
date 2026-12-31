/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // 主色调 - 星屿品牌深蓝
        primary: {
          50: '#f0f5fc',
          100: '#dde9fa',
          200: '#c0d6f6',
          300: '#9cbef0',
          400: '#719fe3',
          500: '#467bc4',
          600: '#244b85',
          700: '#193a69',
          800: '#122d53',
          900: '#0c203e',
          950: '#07152b'
        },
        // 辅助色 - 星屿品牌金（克制点缀：描边 / active 指示 / 图标底）
        accent: {
          50: '#fffaef',
          100: '#fdf0cf',
          200: '#f7e1a9',
          300: '#f1d28d',
          400: '#e6bf71',
          500: '#d9af5f',
          600: '#b88a39',
          700: '#916823',
          800: '#74501c',
          900: '#5c401b',
          950: '#34220c'
        },
        // 深色模式背景 - 深海军蓝阶（950 页面底 / 900 表体 / 800 卡片与表头；侧栏用 primary-900 品牌深蓝）
        dark: {
          50: '#f5f7fa',
          100: '#e9eef5',
          200: '#cfd9e7',
          300: '#a5b4cb',
          400: '#889ab5',
          500: '#637793',
          600: '#40516c',
          700: '#293850',
          800: '#1b2940',
          900: '#111d31',
          950: '#0a1120'
        }
      },
      fontFamily: {
        sans: [
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'PingFang SC',
          'Hiragino Sans GB',
          'Microsoft YaHei',
          'sans-serif'
        ],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'Monaco', 'Consolas', 'monospace']
      },
      boxShadow: {
        glass: '0 8px 32px rgba(0, 0, 0, 0.08)',
        'glass-sm': '0 4px 16px rgba(0, 0, 0, 0.06)',
        glow: '0 0 20px rgba(70, 123, 196, 0.28)',
        'glow-lg': '0 0 40px rgba(70, 123, 196, 0.38)',
        card: '0 1px 3px rgba(10, 20, 40, 0.06), 0 1px 2px rgba(10, 20, 40, 0.04)',
        'card-hover': '0 10px 32px rgba(10, 20, 40, 0.12)',
        'inner-glow': 'inset 0 1px 0 rgba(255, 255, 255, 0.1)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #467bc4 0%, #193a69 100%)',
        'gradient-dark': 'linear-gradient(135deg, #1b2940 0%, #0a1120 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.1) 0%, rgba(255,255,255,0.05) 100%)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgba(70, 123, 196, 0.10) 0px, transparent 50%), radial-gradient(at 80% 0%, rgba(217, 175, 95, 0.06) 0px, transparent 50%), radial-gradient(at 0% 50%, rgba(70, 123, 196, 0.07) 0px, transparent 50%)'
      },
      animation: {
        'fade-in': 'fadeIn 0.3s ease-out',
        'slide-up': 'slideUp 0.3s ease-out',
        'slide-down': 'slideDown 0.3s ease-out',
        'slide-in-right': 'slideInRight 0.3s ease-out',
        'scale-in': 'scaleIn 0.2s ease-out',
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
        shimmer: 'shimmer 2s linear infinite',
        glow: 'glow 2s ease-in-out infinite alternate'
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' }
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-10px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' }
        },
        slideInRight: {
          '0%': { opacity: '0', transform: 'translateX(20px)' },
          '100%': { opacity: '1', transform: 'translateX(0)' }
        },
        scaleIn: {
          '0%': { opacity: '0', transform: 'scale(0.95)' },
          '100%': { opacity: '1', transform: 'scale(1)' }
        },
        shimmer: {
          '0%': { backgroundPosition: '-200% 0' },
          '100%': { backgroundPosition: '200% 0' }
        },
        glow: {
          '0%': { boxShadow: '0 0 20px rgba(70, 123, 196, 0.28)' },
          '100%': { boxShadow: '0 0 30px rgba(217, 175, 95, 0.35)' }
        }
      },
      backdropBlur: {
        xs: '2px'
      },
      borderRadius: {
        '4xl': '2rem'
      }
    }
  },
  plugins: []
}

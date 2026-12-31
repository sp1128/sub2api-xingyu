/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // 主色调 - 星屿品牌薄荷青 / 科技青蓝（600 / 700 适配白色文字）
        primary: {
          50: '#effdfa',
          100: '#d3faf2',
          200: '#a8f3e7',
          300: '#70e6d9',
          400: '#35d2c9',
          500: '#12b5b5',
          600: '#007f89',
          700: '#006574',
          800: '#075260',
          900: '#0a414f',
          950: '#042b38'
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
        // 深色模式背景 - 深青蓝海军阶（950 页面底 / 900 表体 / 800 卡片与表头；侧栏用 primary-900 品牌深青蓝）
        dark: {
          50: '#f3f9fa',
          100: '#e3f0f3',
          200: '#c8dfe6',
          300: '#9fbfcd',
          400: '#769eaf',
          500: '#527d91',
          600: '#385d72',
          700: '#234257',
          800: '#142f42',
          900: '#0c2032',
          950: '#061421'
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
        glass: '0 8px 32px rgba(8, 119, 132, 0.09)',
        'glass-sm': '0 4px 16px rgba(8, 119, 132, 0.06)',
        glow: '0 0 20px rgba(18, 181, 181, 0.24)',
        'glow-lg': '0 0 40px rgba(18, 181, 181, 0.34)',
        card: '0 1px 3px rgba(8, 82, 99, 0.06), 0 1px 2px rgba(8, 82, 99, 0.04)',
        'card-hover': '0 10px 32px rgba(8, 119, 132, 0.12)',
        'inner-glow': 'inset 0 1px 0 rgba(210, 255, 249, 0.18)'
      },
      backgroundImage: {
        'gradient-radial': 'radial-gradient(var(--tw-gradient-stops))',
        'gradient-primary': 'linear-gradient(135deg, #007f89 0%, #006f91 50%, #075b87 100%)',
        'gradient-dark': 'linear-gradient(135deg, #142f42 0%, #061421 100%)',
        'gradient-glass':
          'linear-gradient(135deg, rgba(255,255,255,0.28) 0%, rgba(211,250,242,0.10) 100%)',
        'mesh-gradient':
          'radial-gradient(at 40% 20%, rgba(112, 230, 217, 0.18) 0px, transparent 50%), radial-gradient(at 80% 0%, rgba(56, 189, 248, 0.09) 0px, transparent 50%), radial-gradient(at 0% 50%, rgba(53, 210, 201, 0.12) 0px, transparent 50%)'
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
          '0%': { boxShadow: '0 0 20px rgba(18, 181, 181, 0.24)' },
          '100%': { boxShadow: '0 0 30px rgba(53, 210, 201, 0.36)' }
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

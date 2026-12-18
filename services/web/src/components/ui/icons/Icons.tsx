import React from 'react';

/**
 * Íconos SVG mínimos (D-7). El set definitivo sigue pendiente en el DS
 * (iconography en placeholder): si se elige uno, se reemplaza acá.
 */
export type IconProps = Omit<React.SVGProps<SVGSVGElement>, 'children'>;

const BaseIcon: React.FC<IconProps & { children: React.ReactNode }> = ({ children, ...rest }) => (
  <svg
    width={20}
    height={20}
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth={2}
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
    focusable="false"
    {...rest}
  >
    {children}
  </svg>
);

export const ArrowUpIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M12 19V5M5 12l7-7 7 7" />
  </BaseIcon>
);

export const ArrowDownIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M12 5v14M19 12l-7 7-7-7" />
  </BaseIcon>
);

export const CloseIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M6 6l12 12M18 6L6 18" />
  </BaseIcon>
);

export const MinusIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M5 12h14" />
  </BaseIcon>
);

export const PlusIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M12 5v14M5 12h14" />
  </BaseIcon>
);

export const CheckIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M5 12.5l4.5 4.5L19 7.5" />
  </BaseIcon>
);

export const SearchIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <circle cx="11" cy="11" r="6" />
    <path d="M20 20l-4.5-4.5" />
  </BaseIcon>
);

export const GlobeIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <circle cx="12" cy="12" r="9" />
    <path d="M3 12h18M12 3c2.5 2.7 2.5 15.3 0 18M12 3c-2.5 2.7-2.5 15.3 0 18" />
  </BaseIcon>
);

export const UploadIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M12 16V4M7 9l5-5 5 5M5 20h14" />
  </BaseIcon>
);

export const ChevronDownIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M6 9l6 6 6-6" />
  </BaseIcon>
);

export const DotIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <circle cx="12" cy="12" r="4" fill="currentColor" />
  </BaseIcon>
);

export const MenuIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M4 7h16M4 12h16M4 17h16" />
  </BaseIcon>
);

export const ShareIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <circle cx="18" cy="5" r="3" />
    <circle cx="6" cy="12" r="3" />
    <circle cx="18" cy="19" r="3" />
    <path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4" />
  </BaseIcon>
);

export const LinkIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M10 13a5 5 0 0 0 7.1 0l3-3a5 5 0 0 0-7.1-7.1l-1.7 1.7" />
    <path d="M14 11a5 5 0 0 0-7.1 0l-3 3A5 5 0 0 0 11 21.1l1.7-1.7" />
  </BaseIcon>
);

export const MailIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <rect x="3" y="5" width="18" height="14" rx="2" />
    <path d="M3 7l9 6 9-6" />
  </BaseIcon>
);

/*
 * Logos de redes: trazados de Font Awesome Free (brands), licencia CC BY 4.0
 * (https://fontawesome.com/license/free). Monocromos con currentColor.
 */
const BrandIcon: React.FC<IconProps & { box: string; d: string }> = ({ box, d, ...rest }) => (
  <svg
    width={20}
    height={20}
    viewBox={box}
    fill="currentColor"
    aria-hidden="true"
    focusable="false"
    {...rest}
  >
    <path d={d} />
  </svg>
);

export const WhatsAppIcon: React.FC<IconProps> = (props) => (
  <BrandIcon {...props} box="0 0 448 512" d="M380.9 97.1c-41.9-42-97.7-65.1-157-65.1-122.4 0-222 99.6-222 222 0 39.1 10.2 77.3 29.6 111L0 480 117.7 449.1c32.4 17.7 68.9 27 106.1 27l.1 0c122.3 0 224.1-99.6 224.1-222 0-59.3-25.2-115-67.1-157zm-157 341.6c-33.2 0-65.7-8.9-94-25.7l-6.7-4-69.8 18.3 18.6-68.1-4.4-7c-18.5-29.4-28.2-63.3-28.2-98.2 0-101.7 82.8-184.5 184.6-184.5 49.3 0 95.6 19.2 130.4 54.1s56.2 81.2 56.1 130.5c0 101.8-84.9 184.6-186.6 184.6zM325.1 300.5c-5.5-2.8-32.8-16.2-37.9-18-5.1-1.9-8.8-2.8-12.5 2.8s-14.3 18-17.6 21.8c-3.2 3.7-6.5 4.2-12 1.4-32.6-16.3-54-29.1-75.5-66-5.7-9.8 5.7-9.1 16.3-30.3 1.8-3.7 .9-6.9-.5-9.7s-12.5-30.1-17.1-41.2c-4.5-10.8-9.1-9.3-12.5-9.5-3.2-.2-6.9-.2-10.6-.2s-9.7 1.4-14.8 6.9c-5.1 5.6-19.4 19-19.4 46.3s19.9 53.7 22.6 57.4c2.8 3.7 39.1 59.7 94.8 83.8 35.2 15.2 49 16.5 66.6 13.9 10.7-1.6 32.8-13.4 37.4-26.4s4.6-24.1 3.2-26.4c-1.3-2.5-5-3.9-10.5-6.6z" />
);

export const XLogoIcon: React.FC<IconProps> = (props) => (
  <BrandIcon {...props} box="0 0 448 512" d="M357.2 48L427.8 48 273.6 224.2 455 464 313 464 201.7 318.6 74.5 464 3.8 464 168.7 275.5-5.2 48 140.4 48 240.9 180.9 357.2 48zM332.4 421.8l39.1 0-252.4-333.8-42 0 255.3 333.8z" />
);

export const InstagramIcon: React.FC<IconProps> = (props) => (
  <BrandIcon
    {...props}
    box="0 0 448 512"
    d="M224.1 141c-63.6 0-114.9 51.3-114.9 114.9s51.3 114.9 114.9 114.9S339 319.5 339 255.9 287.7 141 224.1 141zm0 189.6c-41.1 0-74.7-33.5-74.7-74.7s33.5-74.7 74.7-74.7 74.7 33.5 74.7 74.7-33.6 74.7-74.7 74.7zm146.4-194.3c0 14.9-12 26.8-26.8 26.8-14.9 0-26.8-12-26.8-26.8s12-26.8 26.8-26.8 26.8 12 26.8 26.8zm76.1 27.2c-1.7-35.9-9.9-67.7-36.2-93.9-26.2-26.2-58-34.4-93.9-36.2-37-2.1-147.9-2.1-184.9 0-35.8 1.7-67.6 9.9-93.9 36.1s-34.4 58-36.2 93.9c-2.1 37-2.1 147.9 0 184.9 1.7 35.9 9.9 67.7 36.2 93.9s58 34.4 93.9 36.2c37 2.1 147.9 2.1 184.9 0 35.9-1.7 67.7-9.9 93.9-36.2 26.2-26.2 34.4-58 36.2-93.9 2.1-37 2.1-147.8 0-184.8zM398.8 388c-7.8 19.6-22.9 34.7-42.6 42.6-29.5 11.7-99.5 9-132.1 9s-102.7 2.6-132.1-9c-19.6-7.8-34.7-22.9-42.6-42.6-11.7-29.5-9-99.5-9-132.1s-2.6-102.7 9-132.1c7.8-19.6 22.9-34.7 42.6-42.6 29.5-11.7 99.5-9 132.1-9s102.7-2.6 132.1 9c19.6 7.8 34.7 22.9 42.6 42.6 11.7 29.5 9 99.5 9 132.1s2.7 102.7-9 132.1z"
  />
);

export const LinkedInIcon: React.FC<IconProps> = (props) => (
  <BrandIcon {...props} box="0 0 448 512" d="M100.3 448l-92.9 0 0-299.1 92.9 0 0 299.1zM53.8 108.1C24.1 108.1 0 83.5 0 53.8 0 39.5 5.7 25.9 15.8 15.8s23.8-15.8 38-15.8 27.9 5.7 38 15.8 15.8 23.8 15.8 38c0 29.7-24.1 54.3-53.8 54.3zM447.9 448l-92.7 0 0-145.6c0-34.7-.7-79.2-48.3-79.2-48.3 0-55.7 37.7-55.7 76.7l0 148.1-92.8 0 0-299.1 89.1 0 0 40.8 1.3 0c12.4-23.5 42.7-48.3 87.9-48.3 94 0 111.3 61.9 111.3 142.3l0 164.3-.1 0z" />
);

export const FacebookIcon: React.FC<IconProps> = (props) => (
  <BrandIcon {...props} box="0 0 320 512" d="M80 299.3l0 212.7 116 0 0-212.7 86.5 0 18-97.8-104.5 0 0-34.6c0-51.7 20.3-71.5 72.7-71.5 16.3 0 29.4 .4 37 1.2l0-88.7C291.4 4 256.4 0 236.2 0 129.3 0 80 50.5 80 159.4l0 42.1-66 0 0 97.8 66 0z" />
);

export const GitHubIcon: React.FC<IconProps> = (props) => (
  <BrandIcon {...props} box="0 0 16 16" d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
);

export const OpenParallaxLogo: React.FC<IconProps> = (props) => {
  const gradientId = `openparallax-logo-${React.useId().replace(/[^a-zA-Z0-9_-]/g, '')}`;
  return (
    <svg
      width={350}
      height={55}
      viewBox="0 0 350 55"
      fill="none"
      aria-hidden="true"
      focusable="false"
      {...props}
    >
      <path d="M76.116 37.432C74.1 37.432 72.228 37.084 70.5 36.388C68.772 35.692 67.26 34.72 65.964 33.472C64.692 32.2 63.696 30.724 62.976 29.044C62.256 27.364 61.896 25.54 61.896 23.572C61.896 21.604 62.244 19.78 62.94 18.1C63.66 16.42 64.656 14.956 65.928 13.708C67.224 12.46 68.736 11.488 70.464 10.792C72.192 10.096 74.076 9.748 76.116 9.748C78.156 9.748 80.04 10.096 81.768 10.792C83.496 11.488 84.996 12.46 86.268 13.708C87.564 14.956 88.56 16.42 89.256 18.1C89.976 19.78 90.336 21.604 90.336 23.572C90.336 25.54 89.976 27.364 89.256 29.044C88.536 30.724 87.528 32.2 86.232 33.472C84.96 34.72 83.46 35.692 81.732 36.388C80.004 37.084 78.132 37.432 76.116 37.432ZM76.116 32.392C77.34 32.392 78.468 32.176 79.5 31.744C80.556 31.312 81.48 30.712 82.272 29.944C83.064 29.152 83.676 28.216 84.108 27.136C84.54 26.056 84.756 24.868 84.756 23.572C84.756 22.276 84.54 21.1 84.108 20.044C83.676 18.964 83.064 18.028 82.272 17.236C81.48 16.444 80.556 15.844 79.5 15.436C78.468 15.004 77.34 14.788 76.116 14.788C74.892 14.788 73.752 15.004 72.696 15.436C71.664 15.844 70.752 16.444 69.96 17.236C69.168 18.028 68.556 18.964 68.124 20.044C67.692 21.1 67.476 22.276 67.476 23.572C67.476 24.868 67.692 26.056 68.124 27.136C68.556 28.216 69.168 29.152 69.96 29.944C70.752 30.712 71.664 31.312 72.696 31.744C73.752 32.176 74.892 32.392 76.116 32.392ZM93.736 37V10.18H104.032C105.88 10.18 107.512 10.504 108.928 11.152C110.368 11.8 111.496 12.76 112.312 14.032C113.128 15.304 113.536 16.876 113.536 18.748C113.536 20.572 113.116 22.12 112.276 23.392C111.46 24.664 110.332 25.636 108.892 26.308C107.476 26.956 105.856 27.28 104.032 27.28H99.316V37H93.736ZM99.316 22.42H104.068C104.86 22.42 105.544 22.264 106.12 21.952C106.696 21.64 107.14 21.208 107.452 20.656C107.788 20.104 107.956 19.468 107.956 18.748C107.956 18.004 107.788 17.356 107.452 16.804C107.14 16.252 106.696 15.82 106.12 15.508C105.544 15.196 104.86 15.04 104.068 15.04H99.316V22.42ZM116.936 37V10.18H134.972V15.04H122.516V21.124H134.252V25.984H122.516V32.14H134.972V37H116.936ZM138.372 37L138.372 10.18L143.872 10.18L154.072 27.6L154.072 10.18L159.572 10.18L159.572 37L154.072 37L143.872 19.6L143.872 37ZM162.972 37V10.18H173.268C175.116 10.18 176.748 10.504 178.164 11.152C179.604 11.8 180.732 12.76 181.548 14.032C182.364 15.304 182.772 16.876 182.772 18.748C182.772 20.572 182.352 22.12 181.512 23.392C180.696 24.664 179.568 25.636 178.128 26.308C176.712 26.956 175.092 27.28 173.268 27.28H168.552V37H162.972ZM168.552 22.42H173.304C174.096 22.42 174.78 22.264 175.356 21.952C175.932 21.64 176.376 21.208 176.688 20.656C177.024 20.104 177.192 19.468 177.192 18.748C177.192 18.004 177.024 17.356 176.688 16.804C176.376 16.252 175.932 15.82 175.356 15.508C174.78 15.196 174.096 15.04 173.304 15.04H168.552V22.42ZM184.372 37L193.372 10.18L199.772 10.18L208.772 37L202.872 37L201.172 31.8L191.972 31.8L190.272 37ZM193.472 27L199.672 27L196.572 17.2ZM211.172 37V10.18H221.468C223.316 10.18 224.948 10.504 226.364 11.152C227.804 11.8 228.932 12.76 229.748 14.032C230.564 15.304 230.972 16.876 230.972 18.748C230.972 20.572 230.552 22.12 229.712 23.392C228.896 24.664 227.768 25.636 226.328 26.308C224.912 26.956 223.292 27.28 221.468 27.28H216.752V37H211.172ZM216.752 22.42H221.504C222.296 22.42 222.98 22.264 223.556 21.952C224.132 21.64 224.576 21.208 224.888 20.656C225.224 20.104 225.392 19.468 225.392 18.748C225.392 18.004 225.224 17.356 224.888 16.804C224.576 16.252 224.132 15.82 223.556 15.508C222.98 15.196 222.296 15.04 221.504 15.04H216.752V22.42ZM219.772 25.2L225.772 25.2L232.172 37L226.172 37ZM233.572 37L242.572 10.18L248.972 10.18L257.972 37L252.072 37L250.372 31.8L241.172 31.8L239.472 37ZM242.672 27L248.872 27L245.772 17.2ZM260.572 37V10.18H266.153V32.14H277.493V37H260.572ZM280.693 37V10.18H286.274V32.14H297.614V37H280.693ZM299.214 37L308.214 10.18L314.614 10.18L323.614 37L317.714 37L316.014 31.8L306.814 31.8L305.114 37ZM308.314 27L314.514 27L311.414 17.2ZM325.014 10.18L331.214 10.18L347.614 37L341.414 37ZM341.414 10.18L347.614 10.18L331.214 37L325.014 37Z" fill="currentColor" />
      <path d="M5.53223 55H0V49.4678H5.53223V55ZM15.4893 48.3613H7.74512V40.6172H15.4893V48.3613ZM27.6592 39.5107H17.7021V29.5527H27.6592V39.5107ZM52 39.5107H42.043V29.5527H52V39.5107ZM38.7236 26.2344H28.7656V16.2764H38.7236V26.2344ZM52 26.2344H42.043V16.2764H52V26.2344ZM38.7236 12.957H28.7656V3H38.7236V12.957ZM52 12.957H42.043V3H52V12.957Z" fill={`url(#${gradientId})`} />
      <defs>
        <linearGradient
          id={gradientId}
          x1="50.8936"
          y1="4.10639"
          x2="1.10638"
          y2="54.4468"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#35D6F2" />
          <stop offset="1" stopColor="#6E5BF2" />
        </linearGradient>
      </defs>
    </svg>
  );
};

export const EditIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M12 20h9" />
    <path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z" />
  </BaseIcon>
);

export const BellIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M18 8a6 6 0 0 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
    <path d="M13.7 21a2 2 0 0 1-3.4 0" />
  </BaseIcon>
);

export const UsersIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
    <circle cx="9" cy="7" r="4" />
    <path d="M23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75" />
  </BaseIcon>
);

export const TrophyIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M8 21h8M12 17v4M7 4h10v5a5 5 0 0 1-10 0V4z" />
    <path d="M17 5h3v2a3 3 0 0 1-3 3M7 5H4v2a3 3 0 0 0 3 3" />
  </BaseIcon>
);

export const ArrowRightIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <path d="M5 12h14M12 5l7 7-7 7" />
  </BaseIcon>
);

export const CalendarIcon: React.FC<IconProps> = (props) => (
  <BaseIcon {...props}>
    <rect x="3" y="4" width="18" height="18" rx="2" />
    <path d="M16 2v4M8 2v4M3 10h18" />
  </BaseIcon>
);

// ---------- Categorías del evento (#782): los íconos de la propuesta visual ----------

/** Trazo fino de los íconos de la propuesta visual. */
const CategoryBase: React.FC<IconProps & { children: React.ReactNode }> = ({ children, ...rest }) => (
  <BaseIcon strokeWidth={1.6} {...rest}>
    {children}
  </BaseIcon>
);

export const FlaskIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M9 3h6M10 3v6l-5 9a2 2 0 0 0 1.8 3h10.4a2 2 0 0 0 1.8-3l-5-9V3" />
    <path d="M7.5 15h9" />
  </CategoryBase>
);

export const CodeIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16" />
  </CategoryBase>
);

export const PulseIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M3 12h4l2-5 4 10 2-5h6" />
  </CategoryBase>
);

export const SchoolIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M2 9l10-5 10 5-10 5z" />
    <path d="M6 11v5c3 2.5 9 2.5 12 0v-5" />
  </CategoryBase>
);

export const PaletteIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M12 3a9 9 0 1 0 0 18c1.6 0 2.2-1.2 1.6-2.4-.7-1.4.3-2.6 1.7-2.6H18a3 3 0 0 0 3-3c0-5.5-4-10-9-10z" />
    <circle cx="7.5" cy="11" r="1" />
    <circle cx="10" cy="7" r="1" />
    <circle cx="15" cy="7.5" r="1" />
  </CategoryBase>
);

export const LeafIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M5 19C5 10 11 5 20 5c0 9-5 15-14 15" />
    <path d="M5 19l8-8" />
  </CategoryBase>
);

export const BriefcaseIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <rect x="3" y="7" width="18" height="13" rx="2" />
    <path d="M9 7V5h6v2M3 12h18" />
  </CategoryBase>
);

export const PeopleIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <circle cx="9" cy="8" r="3.2" />
    <path d="M3 20c0-3.3 2.7-6 6-6s6 2.7 6 6" />
    <path d="M16 4.6a3 3 0 0 1 0 6M21 20c0-2.6-1.6-4.9-4-5.7" />
  </CategoryBase>
);

export const ToolIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.5 2.5-2.5-.6-.6-2.5z" />
  </CategoryBase>
);

export const ShapesIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <rect x="4" y="4" width="6" height="6" rx="1" />
    <rect x="14" y="4" width="6" height="6" rx="1" />
    <rect x="4" y="14" width="6" height="6" rx="1" />
    <circle cx="17" cy="17" r="3" />
  </CategoryBase>
);

/** Vista en cuadrícula del listado de eventos. */
export const GridIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <rect x="4" y="4" width="6" height="6" rx="1" />
    <rect x="14" y="4" width="6" height="6" rx="1" />
    <rect x="4" y="14" width="6" height="6" rx="1" />
    <rect x="14" y="14" width="6" height="6" rx="1" />
  </CategoryBase>
);

/** Vista en lista del listado de eventos. */
export const ListIcon: React.FC<IconProps> = (props) => (
  <CategoryBase {...props}>
    <path d="M4 7h16M4 12h16M4 17h16" />
  </CategoryBase>
);

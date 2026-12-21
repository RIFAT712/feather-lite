import { ImageResponse } from "next/og";

export const runtime = "nodejs";
export const alt = "Feather – Wikimedia Article Contest & Judging Platform";
export const size = {
  width: 1200,
  height: 630,
};
export const contentType = "image/png";

export default function Image() {
  return new ImageResponse(
    (
      <div
        style={{
          height: "100%",
          width: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "space-between",
          backgroundColor: "#090d16",
          padding: "60px 70px",
          fontFamily: "sans-serif",
          position: "relative",
        }}
      >
        {/* Ambient background glow */}
        <div
          style={{
            position: "absolute",
            top: "-120px",
            right: "-100px",
            width: "500px",
            height: "500px",
            borderRadius: "50%",
            background: "radial-gradient(circle, rgba(255, 255, 255, 0.08) 0%, rgba(9, 13, 22, 0) 70%)",
          }}
        />

        {/* Top Header / Brand */}
        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
          <div style={{ display: "flex", alignItems: "center", gap: "16px" }}>
            <svg width="48" height="60" viewBox="136 25 998 1251">
              <defs>
                <clipPath id="og-vane"><path d="M863.4,147.4 C870.8,124.4 879.3,102.3 888.5,80.0 C866.0,89.9 840.2,100.8 821.6,117.3 C787.0,147.8 768.5,195.9 750.0,236.9 C756.3,201.2 766.8,168.6 779.4,134.7 C740.5,157.1 703.4,181.8 668.0,209.4 C646.6,226.2 624.9,243.1 609.6,265.9 C574.5,318.5 562.0,400.2 551.9,461.8 C544.2,397.7 547.4,360.0 561.1,297.4 C528.8,323.7 499.7,354.0 472.5,385.5 C444.7,417.8 418.5,452.2 405.5,493.3 C392.9,532.9 390.9,608.3 387.5,651.7 C378.8,606.4 373.6,561.1 370.0,515.2 C320.0,581.8 283.7,657.2 280.2,741.7 C279.0,771.2 283.4,800.1 287.9,829.2 C263.9,790.5 254.5,761.7 245.7,717.2 C234.3,780.6 241.7,814.4 263.4,873.8 C236.9,860.1 227.3,857.2 197.3,856.7 C207.6,863.2 218.9,869.1 228.0,877.4 C251.8,899.2 258.6,928.2 262.7,958.8 C320.4,861.8 377.9,765.2 443.4,673.2 C597.7,456.7 783.6,261.2 1006.2,114.3 C965.4,150.2 924.0,184.7 884.9,222.6 C725.7,376.7 583.2,549.3 462.2,734.9 C427.1,788.8 393.3,843.4 361.4,899.2 C342.5,932.2 322.8,965.2 308.2,1000.4 C345.2,981.9 388.2,963.8 430.1,978.1 C443.5,982.7 454.4,991.8 465.8,999.9 C453.6,963.3 445.1,957.8 411.5,940.4 C488.1,936.2 538.8,923.4 599.2,874.3 C546.1,885.6 508.7,889.6 454.2,885.3 C494.4,877.1 534.1,869.0 571.7,852.0 C656.6,813.7 712.5,742.3 762.8,666.6 C709.3,682.4 660.4,688.8 604.8,691.0 C685.9,649.4 770.2,609.4 842.5,553.0 C791.5,566.9 745.9,576.4 692.7,575.7 C754.9,558.2 823.6,541.2 874.4,498.8 C913.3,466.4 949.6,405.0 978.4,362.4 C931.8,375.6 887.0,382.4 838.6,384.4 C893.2,367.9 966.7,348.8 1009.3,309.4 C1032.5,287.9 1048.4,256.6 1064.9,230.0 C1044.8,230.1 1025.3,231.2 1005.3,233.4 C1031.1,222.2 1060.4,212.2 1080.7,192.1 C1095.2,177.7 1103.0,156.9 1109.5,137.9 C1122.2,101.3 1130.6,64.7 1132.7,25.9 C1078.2,36.5 1024.1,50.1 971.4,67.7 C948.1,75.4 919.8,82.4 900.2,97.8 C884.8,109.8 874.4,131.7 863.4,147.4 Z" /></clipPath>
                <clipPath id="og-left"><path d="M-260.6,1932.6 L151.7,1247.0 C161.0,1231.3 170.4,1215.7 181.2,1201.0 C194.2,1183.2 209.4,1167.0 220.0,1147.5 C229.5,1130.1 235.5,1111.1 242.9,1092.8 C250.3,1074.6 258.7,1057.0 267.5,1039.5 C313.1,949.2 364.3,861.6 419.1,776.6 C575.3,534.0 784.7,288.4 1012.4,110.3 C1050.6,80.4 1091.0,53.3 1131.0,26.0 L1791.8,-424.9 L-1328.0,-2928.4 L-3380.4,-570.9 Z" /></clipPath>
              </defs>
              <g clipPath="url(#og-vane)">
                <rect width="1280" height="1280" fill="#900" />
                <path fill="#396" d="M17.3,905.5 L483.0,723.5 C507.7,713.5 532.2,703.2 558.1,697.1 C590.3,689.6 621.9,687.2 654.3,678.0 C700.3,664.9 743.5,642.6 791.3,637.3 L1284.3,554.4 L3787.8,-2565.3 L2520.7,-2214.2 Z" />
                <path fill="#900" d="M241.6,585.1 L713.6,420.1 C746.9,408.1 780.3,397.3 814.9,389.5 C845.3,382.6 876.4,378.8 906.7,371.1 C948.1,360.5 974.7,341.6 1017.0,356.0 L1501.2,480.7 L4004.6,-2639.1 L2745.0,-2534.7 Z" />
                <g clipPath="url(#og-left)">
                  <rect width="1280" height="1280" fill="#069" />
                  <path fill="#396" d="M525.5,1024.3 L550.4,524.9 C553.6,477.9 549.3,430.7 556.0,383.9 C560.5,351.9 575.0,315.1 571.6,283.0 C570.8,275.6 567.9,269.3 565.7,262.3 L460.0,-226.4 L2963.4,-3346.1 L3028.9,-2095.5 Z" />
                  <path fill="#069" d="M605.1,815.0 L725.9,329.8 C736.0,291.2 743.9,251.9 756.9,214.1 C767.8,182.4 786.6,148.7 787.0,114.4 C787.1,107.7 785.0,101.6 784.0,95.0 L765.7,-404.7 L3269.2,-3524.4 L3108.5,-2304.8 Z" />
                </g>
              </g>
              <path fill="#d5dde8" fillRule="evenodd" d="M136.8,1275.8 C173.8,1229.5 193.3,1205.5 243.2,1173.1 C253.8,1116.9 277.4,1067.7 302.7,1016.9 C335.3,951.6 371.2,888.3 409.2,826.0 C581.6,543.1 777.5,317.0 1026.4,99.5 C864.8,221.4 716.3,361.5 587.7,518.1 C497.0,628.5 416.7,746.3 341.8,868.0 C265.3,992.4 184.2,1137.9 136.8,1275.8 Z M215.0,1159.9 a7.3,7.3 0 1,0 14.7,0 a7.3,7.3 0 1,0 -14.7,0 Z" />
            </svg>
            <div style={{ display: "flex", alignItems: "center" }}>
              <span style={{ fontSize: "38px", fontWeight: "900", color: "#ffffff", letterSpacing: "-0.03em" }}>
                Feather
              </span>
            </div>
          </div>

          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: "8px",
              color: "#94a3b8",
              fontSize: "15px",
              fontWeight: "600",
            }}
          >
            <span>Wikimedia Toolforge</span>
          </div>
        </div>

        {/* Hero Headline & Subtitle */}
        <div style={{ display: "flex", flexDirection: "column", gap: "18px", maxWidth: "950px" }}>
          <h1
            style={{
              fontSize: "52px",
              fontWeight: "800",
              color: "#f8fafc",
              lineHeight: 1.15,
              letterSpacing: "-0.02em",
              margin: 0,
            }}
          >
            Wikimedia Article Contest &amp; Judging Platform
          </h1>
          <p
            style={{
              fontSize: "22px",
              color: "#94a3b8",
              lineHeight: 1.45,
              margin: 0,
            }}
          >
            High-throughput contest management, real-time leaderboards, automated talk-page notifications, and scarcity-first jury evaluation for Wikipedia communities.
          </p>
        </div>

        {/* Bottom Feature Badges & Wikimedia Ecosystem */}
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            borderTop: "1px solid rgba(148, 163, 184, 0.15)",
            paddingTop: "28px",
          }}
        >
          <div style={{ display: "flex", gap: "12px" }}>
            {["50,000+ Scale", "Scarcity-First Balancing", "Multi-Wiki Integration", "Unicode Bengali"].map(
              (pill, idx) => (
                <div
                  key={idx}
                  style={{
                    backgroundColor: "rgba(255, 255, 255, 0.05)",
                    border: "1px solid rgba(255, 255, 255, 0.1)",
                    color: "#e2e8f0",
                    fontSize: "14px",
                    fontWeight: "600",
                    padding: "6px 14px",
                    borderRadius: "8px",
                  }}
                >
                  {pill}
                </div>
              )
            )}
          </div>

          <div
            style={{
              color: "#64748b",
              fontSize: "14px",
              fontWeight: "500",
            }}
          >
            Wikipedia • Wikisource • Wiktionary • Commons
          </div>
        </div>
      </div>
    ),
    {
      ...size,
    }
  );
}

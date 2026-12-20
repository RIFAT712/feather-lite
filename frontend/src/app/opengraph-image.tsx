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
            <svg width="48" height="60" viewBox="0 0 574 715">
                <path fill="#069" d="M235.99,255.33l2.07.7c.7,12.69,1.43,27.57-3.14,39.46-52.99,65.14-100.44,134.2-143.14,206.83l-24.28,41.31c-.46-19.23-6.62-36.5-20.32-49.19-4.79-4.43-10.4-6.64-16.53-10.12,12.48-4.53,27.13,1.44,38.33,9.86-7.36-16.78-12.67-32.8-14.2-50.46-.58-6.7-1.47-12.67-.25-19.32s0-14.11,4.02-21.21c2.32,17.97,6.79,34.58,15.73,50.12,2.49,4.32,3.93,9.3,8.13,12.18-9.68-44.98-3.97-88.49,15.35-128.79,9.13-19.04,19.36-36.51,33.6-53.53-3.63,28.07-.57,55.73,9.14,81.78.49-5.17.88-10.17.09-14.98s-.13-8.48.02-13.26l.52-16.6c3.67-30.78,8.57-56.92,26.72-83.2,12.08-17.51,25.9-32.89,40.42-48.27,4.86-5.15,9.12-10.19,14.72-14.59,6.36-5,10.81-11.98,18.32-15.81-3.87,15.89-6.66,29.93-8.07,45.08l-.03,26.37L235.99,255.33Z" />
                <path fill="#396" d="M262.34,388.69c-24.62-.06-48.8,9.7-71.24,20.2l-5.26.32c2.07-5,4.34-9.94,7.25-14.53,35.94-56.59,80.28-110.57,122.82-161.89q3.52-5.24,6.44-2.83l4.75-4.31c16.11-8.5,42.44-15.21,60.57-19.03.98-.2,2.02-.12,3.09-.01s2.18.35,3.25.64c.22.87.93,1.18,1.98,1.15l16.78-.41c24.3-.59,47.8-4.88,71.45-12.71l-34.38,49.82c-7.94,11.5-16.66,21.6-27.17,30.77-30.21,22.82-70.58,35.17-106.59,44.07l20.85-.03c23.38-1.81,45.41-6.76,68.7-13.91-7.14,10.96-15.09,19.94-24.43,28.42" />
                <path fill="#900" d="M96.46,564.97l-1.38-1.69c23.71-46.38,52.89-96.62,82.81-142.18,1.41-2.14,3.08-4.12,4.77-6.09s3.51-3.84,5.36-5.69c19.82-9.7,39.77-17.79,61.57-21.71l15.95-.87,18.47-.79c25.43-1.1,49.77-5.24,74.79-13.75-14.62,22.3-29.58,42.81-47.31,62.15-36.14,39.42-81.44,57.67-133.28,65.14l12.86,1.06c24.21,1.99,47.35-1.06,72.34-7.65-28.45,27.32-70.48,39.65-111.47,38.33,17.85,6.63,32.25,15.79,32.88,35.45-14.96-15.27-27.99-16.7-47.38-15.36-11.64.8-22.33,5.18-32.75,9.89C101.74,562.54,99.49,564.88,96.46,564.97Z" />
                <path fill="#900" d="M534.44,118.59l-20.89,32.39c-9.07,14.07-21.6,23.24-36.68,30.51-27.2,13.09-55.42,22.66-84.63,29.02-24.63,5.37-48.62,12.05-71.66,22.71-2.54-1.18-1.68-2.73-.15-4.48,53.01-61,109.9-120.37,171.66-171.08,1.24-1.59,2.52-3.15,3.9-4.62s2.75-2.89,4.31-4.07c20.41-15.35,41.25-30.24,62.6-44.24,1.64-1.07,3.45-1.86,5.29-2.66s3.74-1.45,5.65-2.07c-.88,17.57-4,34.73-9.42,52.04-4.42,14.1-8.72,27.86-16.89,40.25-10.32,15.67-52.15,30.69-72.21,35.72" />
                <path fill="#d5dde8" d="M317.74,237.24q-70.43,82.87-130.29,173.6c-29.75,44.85-57.48,91.63-83.47,139.6l-8.09,16.05-19.9,40.04-3.95,9.12c-7.22,16.67-13.08,33.24-15.31,51.36-20.34,11.81-37.53,27.14-51,45.98-.95,1.33-2.95,1.38-3.73.91-.85-.51-2.4-1.95-1.91-3.42,6.78-20.24,15.15-39.09,24.68-58.17l24.72-49.51c65.73-124.29,148.89-253.71,242.8-358.01l11.95-13.27,11.56-12.5,19.08-20.01,44.8-44.77,18.02-17.05,10.47-9.62,38.95-33.87,24.69-20.11c.45-.76,22.21-17.58,22.62-17.96,3.6-3.29-5.11,1.37-1.21-.46l2.25.86c-.44,1.14-.89,1.86-2.25,3.05q-89.96,78.72-167.87,169.29" />
                <path fill="#396" d="M350.15,133.12l1.75,1.43q-4.89,21.81-10.65,43.47l-3,3.78-36.34,38.17-15.13,16.01-10.61,11.4-19.6,22.34-21.65,25.77,1.94-29.55-.87-10.61c3.59-33.44,11.22-66.41,23.93-97.82,6.55-16.2,15.64-28.37,29.04-39.34,25.25-20.67,51.48-39.69,79.63-55.06C358.52,86.42,351.61,109.45,350.15,133.12Z" />
                <path fill="#069" d="M573.84,0c-27.96,17.95-55.15,37.5-81.75,57.66l-8.78,6.26-11.02,7.84c-5.52,2.89-7.22,4.62-9.25,6.06-33.12,23.66-64.65,48.44-94.7,75.82l-14.16,12.91c-6.41,5.84-11.62,12.59-19.31,16.89l10.14-40.09,1.76-8.6c8.76-24.93,25.83-62.13,44.07-80.3,6.57-6.54,15.55-10.07,23.41-14.6,5.61-3.24,10.71-6.15,17.38-8.11-5.44,12.97-11.02,24.53-14.26,38.89,10.18-15.38,21.62-34.79,37.03-47.68" />
                <circle fill="#fff" cx="44.34" cy="659.23" r="4.07" />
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

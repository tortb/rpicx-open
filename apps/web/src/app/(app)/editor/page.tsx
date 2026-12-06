"use client";

import { Suspense } from "react";
import { LoaderCircle } from "lucide-react";
import ImageEditor from "@/components/image-editor";

export default function EditorPage() {
  return (
    <Suspense fallback={
      <div className="flex h-screen items-center justify-center bg-[#1a1a1a]">
        <LoaderCircle className="animate-spin text-white/40" size={32} />
      </div>
    }>
      <ImageEditor />
    </Suspense>
  );
}

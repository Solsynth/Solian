//
//  QRCodeImage.swift
//  Solian Watch App
//
//  Renders a vendored `QRCode` matrix to a `UIImage` with an in-memory cache
//  and single fill-color setup outside the module loop.
//

import CoreGraphics
import UIKit

private final class QRImageCacheBox: @unchecked Sendable {
    let cache: NSCache<NSString, UIImage> = {
        let c = NSCache<NSString, UIImage>()
        c.countLimit = 12
        return c
    }()
}

private let qrImageCache = QRImageCacheBox()

func renderQRImage(from qr: QRCode, dimension: CGFloat) -> UIImage? {
    let modules = qr.size
    guard modules > 0, dimension > 0 else { return nil }
    let modulePx = dimension / CGFloat(modules)
    let size = CGSize(width: dimension, height: dimension)
    let colorSpace = CGColorSpaceCreateDeviceRGB()
    let bitmapInfo = CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue)
    guard let ctx = CGContext(
        data: nil,
        width: Int(dimension),
        height: Int(dimension),
        bitsPerComponent: 8,
        bytesPerRow: 0,
        space: colorSpace,
        bitmapInfo: bitmapInfo.rawValue
    ) else { return nil }

    // White background
    ctx.setFillColor(UIColor.white.cgColor)
    ctx.fill(CGRect(origin: .zero, size: size))

    // Draw dark modules in a single fill color state
    ctx.setFillColor(UIColor.black.cgColor)
    for y in 0..<modules {
        let yPos = CGFloat(y) * modulePx
        for x in 0..<modules {
            if qr.getModule(x: x, y: y) {
                ctx.fill(CGRect(
                    x: CGFloat(x) * modulePx,
                    y: yPos,
                    width: modulePx,
                    height: modulePx
                ))
            }
        }
    }

    guard let cgImage = ctx.makeImage() else { return nil }
    return UIImage(cgImage: cgImage)
}

func makeQRImage(text: String, dimension: CGFloat, ecl: QRCodeECC = .high) -> UIImage? {
    guard !text.isEmpty else { return nil }
    let cacheKey = "\(text)|\(Int(dimension))|\(ecl)" as NSString
    if let cached = qrImageCache.cache.object(forKey: cacheKey) {
        return cached
    }
    guard let qr = try? QRCode.encode(text: text, ecl: ecl),
          let image = renderQRImage(from: qr, dimension: dimension) else {
        return nil
    }
    qrImageCache.cache.setObject(image, forKey: cacheKey)
    return image
}

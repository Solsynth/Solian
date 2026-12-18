//
//  FlowLayout.swift
//  Solian Watch App
//
//  Custom wrapping FlowLayout for tags, categories, and mixed text+sticker flows.
//

import SwiftUI

struct FlowLayout: Layout {
    var alignment: HorizontalAlignment = .leading
    var spacing: CGFloat = 6

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let containerWidth = proposal.width ?? .infinity
        var currentX: CGFloat = 0
        var currentY: CGFloat = 0
        var lineHeight: CGFloat = 0
        var maxLineWidth: CGFloat = 0
        var hasItemOnLine = false

        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if hasItemOnLine && currentX + size.width > containerWidth {
                maxLineWidth = max(maxLineWidth, max(0, currentX - spacing))
                currentX = 0
                currentY += lineHeight + spacing
                lineHeight = 0
                hasItemOnLine = false
            }

            currentX += size.width + spacing
            lineHeight = max(lineHeight, size.height)
            hasItemOnLine = true
        }

        maxLineWidth = max(maxLineWidth, max(0, currentX - spacing))
        let totalHeight = currentY + lineHeight
        let resolvedWidth = proposal.width ?? maxLineWidth
        return CGSize(width: resolvedWidth, height: totalHeight)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let containerWidth = bounds.width
        var currentX: CGFloat = 0
        var currentY: CGFloat = 0
        var lineHeight: CGFloat = 0
        var lineElements: [(offset: Int, size: CGSize)] = []

        func placeLine() {
            guard !lineElements.isEmpty else { return }
            let lineWidth = lineElements.reduce(CGFloat(0)) { $0 + $1.size.width }
                + CGFloat(max(0, lineElements.count - 1)) * spacing

            let startX: CGFloat
            switch alignment {
            case .center:
                startX = bounds.minX + max(0, (containerWidth - lineWidth) / 2)
            case .trailing:
                startX = bounds.maxX - lineWidth
            default:
                startX = bounds.minX
            }

            var xOffset = startX
            for (offset, size) in lineElements {
                let yOffset = bounds.minY + currentY + (lineHeight - size.height) / 2
                subviews[offset].place(
                    at: CGPoint(x: xOffset, y: yOffset),
                    proposal: ProposedViewSize(size)
                )
                xOffset += size.width + spacing
            }
            lineElements.removeAll(keepingCapacity: true)
        }

        for (offset, subview) in subviews.enumerated() {
            let size = subview.sizeThatFits(.unspecified)
            if currentX + size.width > containerWidth && !lineElements.isEmpty {
                placeLine()
                currentX = 0
                currentY += lineHeight + spacing
                lineHeight = 0
            }

            lineElements.append((offset, size))
            currentX += size.width + spacing
            lineHeight = max(lineHeight, size.height)
        }
        placeLine()
    }
}

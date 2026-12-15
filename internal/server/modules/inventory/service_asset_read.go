package inventory

import (
	"context"
)

// withLive decorates assets with their latest live sample (null when the
// cache holds nothing fresh).
func (m *Module) withLive(items []Asset) {
	for i := range items {
		m.decorate(&items[i])
	}
}

func (m *Module) decorate(a *Asset) {
	a.Live = nil
	if s, ok := m.live.Get(a.ID); ok {
		s.TS = s.TS.UTC()
		a.Live = &s
	}
}

// listAssets serves GET /assets.
func (m *Module) listAssets(ctx context.Context, f assetFilter) ([]Asset, int, error) {
	items, total, err := listAssets(ctx, m.pool, f)
	if err != nil {
		return nil, 0, err
	}
	m.withLive(items)
	return items, total, nil
}

// assetDetail serves GET /assets/{id}: the asset, its ancestors (root
// first), direct children, interfaces and filesystems.
func (m *Module) assetDetail(ctx context.Context, id string) (AssetDetail, error) {
	a, err := getAsset(ctx, m.pool, id)
	if err != nil {
		return AssetDetail{}, err
	}
	m.decorate(&a)
	d := AssetDetail{Asset: a}
	if d.Ancestors, err = ancestorRefs(ctx, m.pool, id); err != nil {
		return AssetDetail{}, err
	}
	if d.Children, err = childAssets(ctx, m.pool, id); err != nil {
		return AssetDetail{}, err
	}
	m.withLive(d.Children)
	if d.Interfaces, err = assetInterfaces(ctx, m.pool, id); err != nil {
		return AssetDetail{}, err
	}
	if d.Filesystems, err = assetFilesystems(ctx, m.pool, id); err != nil {
		return AssetDetail{}, err
	}
	return d, nil
}

// assetTree serves GET /assets/tree.
func (m *Module) assetTree(ctx context.Context, locationFilter string) (AssetTree, error) {
	locs, rows, err := loadTree(ctx, m.pool, locationFilter)
	if err != nil {
		return AssetTree{}, err
	}
	return buildTree(locs, rows), nil
}
